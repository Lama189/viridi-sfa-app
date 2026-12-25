package worker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

type memOutboxRepo struct {
	uow.OutboxRepository
	msgs      []*domain.OutboxMessage
	processed map[uuid.UUID]bool
}

func (r *memOutboxRepo) ListUnprocessed(_ context.Context, limit int) ([]*domain.OutboxMessage, error) {
	var out []*domain.OutboxMessage
	for _, m := range r.msgs {
		if !r.processed[m.ID] {
			out = append(out, m)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}
func (r *memOutboxRepo) MarkProcessed(_ context.Context, id uuid.UUID) error {
	r.processed[id] = true
	return nil
}

type memAssignRepo struct {
	uow.RetailPointAssignmentRepository
	byRP map[uuid.UUID]*domain.RetailPointAssignment
}

func (r *memAssignRepo) GetByRetailPointID(_ context.Context, rpID uuid.UUID) (*domain.RetailPointAssignment, error) {
	return r.byRP[rpID], nil
}

type memNotifRepo struct {
	uow.NotificationRepository
	items []*domain.Notification
}

func (r *memNotifRepo) AddOnce(_ context.Context, n *domain.Notification) (bool, error) {
	for _, item := range r.items {
		if item.ID == n.ID {
			return false, nil
		}
	}
	r.items = append(r.items, n)
	return true, nil
}

type memPointRepo struct {
	uow.RetailPointRepository
	point *domain.RetailPoint
}

func (r *memPointRepo) GetByID(_ context.Context, _ uuid.UUID) (*domain.RetailPoint, error) {
	return r.point, nil
}

type memOrdRepo struct {
	uow.OrderRepository
	items map[uuid.UUID]*domain.Order
}

func (r *memOrdRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Order, error) {
	return r.items[id], nil
}

type workerUOW struct {
	uow.UnitOfWork
	outbox  *memOutboxRepo
	assigns *memAssignRepo
	notifs  *memNotifRepo
	orders  *memOrdRepo
	points  *memPointRepo
}

func (u *workerUOW) Outbox() uow.OutboxRepository { return u.outbox }
func (u *workerUOW) RetailPointAssignments() uow.RetailPointAssignmentRepository {
	return u.assigns
}
func (u *workerUOW) Notifications() uow.NotificationRepository { return u.notifs }
func (u *workerUOW) Orders() uow.OrderRepository               { return u.orders }
func (u *workerUOW) RetailPoints() uow.RetailPointRepository   { return u.points }

type workerMgr struct {
	u       *workerUOW
	lastErr error
}

func (m *workerMgr) Do(_ context.Context, fn func(uow.UnitOfWork) error) error {
	m.lastErr = fn(m.u)
	return m.lastErr
}

type fakePublisher struct {
	published []*domain.OutboxMessage
	fail      bool
	failOn    uuid.UUID
	closed    chan *amqp.Error
}

func (p *fakePublisher) Closed() <-chan *amqp.Error { return p.closed }

func (p *fakePublisher) Publish(_ context.Context, msg *domain.OutboxMessage) error {
	if p.fail || msg.ID == p.failOn {
		return errors.New("rabbit down")
	}
	p.published = append(p.published, msg)
	return nil
}

func TestOutboxRelayProcessBatchAndRun(t *testing.T) {
	m1 := domain.NewOutboxMessage("order.created", domain.AggregateOrder, uuid.New(), map[string]any{"k": "v"}, time.Now())
	m2 := domain.NewOutboxMessage("order.confirmed", domain.AggregateOrder, uuid.New(), map[string]any{"k": "v2"}, time.Now())

	u := &workerUOW{
		outbox: &memOutboxRepo{
			msgs:      []*domain.OutboxMessage{m1, m2},
			processed: map[uuid.UUID]bool{},
		},
	}
	pub := &fakePublisher{fail: true}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	relay := NewOutboxRelay(&workerMgr{u: u}, pub, config.RelayConfig{PollInterval: 5 * time.Millisecond, BatchSize: 10}, logger)

	// Failure leaves messages unprocessed
	if err := relay.processBatch(context.Background()); err == nil {
		t.Fatal("expected error when publisher fails")
	}
	if len(u.outbox.processed) != 0 {
		t.Fatalf("expected 0 processed on failure, got %d", len(u.outbox.processed))
	}

	// Recovery publishes and marks both processed
	pub.fail = false
	if err := relay.processBatch(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pub.published) != 2 || len(u.outbox.processed) != 2 {
		t.Fatalf("expected 2 published and 2 processed, got pub=%d proc=%d", len(pub.published), len(u.outbox.processed))
	}

	// Run stops cleanly on context cancel
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := relay.Run(ctx); err != nil {
		t.Fatalf("relay.Run returned error: %v", err)
	}
}

// The process has to exit so that Docker restarts it with a new connection.
func TestOutboxRelayStopsWhenConnectionIsLost(t *testing.T) {
	pub := &fakePublisher{closed: make(chan *amqp.Error, 1)}
	relay := NewOutboxRelay(nil, pub, config.RelayConfig{PollInterval: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	pub.closed <- amqp.ErrClosed
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := relay.Run(ctx); err == nil {
		t.Fatal("expected an error after the connection is lost")
	}
}

// Messages published before a failure must stay processed, otherwise they are sent twice.
func TestOutboxRelayKeepsPublishedMessages(t *testing.T) {
	first := domain.NewOutboxMessage("order.created", domain.AggregateOrder, uuid.New(), nil, time.Now())
	second := domain.NewOutboxMessage("order.planned", domain.AggregateOrder, uuid.New(), nil, time.Now())
	u := &workerUOW{outbox: &memOutboxRepo{msgs: []*domain.OutboxMessage{first, second}, processed: map[uuid.UUID]bool{}}}
	mgr := &workerMgr{u: u}
	pub := &fakePublisher{failOn: second.ID}
	relay := NewOutboxRelay(mgr, pub, config.RelayConfig{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := relay.processBatch(context.Background()); err == nil {
		t.Fatal("the publish error must be reported")
	}
	if mgr.lastErr != nil {
		t.Fatalf("the transaction must be committed, got %v", mgr.lastErr)
	}
	pub.failOn = uuid.Nil
	if err := relay.processBatch(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(pub.published) != 2 || pub.published[0] != first || pub.published[1] != second {
		t.Fatalf("each message must be published once, got %d", len(pub.published))
	}
}

type fakePush struct{ titles, bodies []string }

func (p *fakePush) SendToEmployee(_ context.Context, _ uuid.UUID, title, body string, _ map[string]string) (int, error) {
	p.titles, p.bodies = append(p.titles, title), append(p.bodies, body)
	return 1, nil
}

func TestOrderEventsConsumerHandleDelivery(t *testing.T) {
	empID := uuid.New()
	point, _ := domain.NewRetailPoint("Лавка", "Ташкент", domain.ClientTypeB)
	order := domain.NewOrder(uuid.New(), empID, point.ID, nil)
	u := &workerUOW{
		assigns: &memAssignRepo{byRP: map[uuid.UUID]*domain.RetailPointAssignment{
			point.ID: domain.NewRetailPointAssignment(point.ID, &empID),
		}},
		notifs: &memNotifRepo{},
		orders: &memOrdRepo{items: map[uuid.UUID]*domain.Order{order.ID: order}},
		points: &memPointRepo{point: point},
	}
	push := &fakePush{}
	consumer := NewOrderEventsConsumer(nil, &workerMgr{u: u}, push, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	if err := consumer.handleDelivery(ctx, amqp.Delivery{Body: []byte("{bad")}); err == nil {
		t.Fatal("expected JSON error")
	}

	body, _ := json.Marshal(map[string]any{
		"order_id":         order.ID.String(),
		"retail_point_id":  point.ID.String(),
		"planned_visit_id": uuid.NewString(),
		"plan_date":        "2026-12-28",
	})
	for _, key := range []string{"order.created", "order.confirmed", "order.delivered", "order.paid"} {
		if err := consumer.handleDelivery(ctx, amqp.Delivery{RoutingKey: key, Body: body}); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
	}
	if len(u.notifs.items) != 0 || len(push.titles) != 0 {
		t.Fatalf("only planned orders are announced, got %d", len(u.notifs.items))
	}

	planned := amqp.Delivery{MessageId: uuid.NewString(), RoutingKey: "order.planned", Body: body}
	for range 2 {
		if err := consumer.handleDelivery(ctx, planned); err != nil {
			t.Fatal(err)
		}
	}
	if len(u.notifs.items) != 1 || len(push.titles) != 1 {
		t.Fatalf("a repeated event must be ignored, got %d notifications, %d pushes", len(u.notifs.items), len(push.titles))
	}
	n := u.notifs.items[0]
	want := "Заказ #" + order.ID.String()[:8] + " назначен на визит в торговую точку «Лавка» 28.12.2026."
	if n.EmployeeID != empID || n.Title != "Заказ назначен на ваш визит" || n.Body != want {
		t.Fatalf("unexpected notification %+v", n)
	}
	if push.bodies[0] != "Точка «Лавка», 28.12.2026" {
		t.Fatalf("unexpected push body %q", push.bodies[0])
	}
}

func TestRouteSchedulerDueSlot(t *testing.T) {
	sched := NewRouteScheduler(nil, config.SchedulerConfig{Hour: 22, Minute: 30}, nil)
	at := func(day, hour, minute int) time.Time {
		return time.Date(2026, 12, day, hour, minute, 0, 0, domain.BusinessLocation).UTC()
	}
	for _, tc := range []struct {
		name string
		now  time.Time
		want bool
	}{
		{"before", at(27, 22, 29), false},
		{"exact minute", at(27, 22, 30), true},
		{"late within an hour", at(27, 23, 29), true},
		{"too late", at(27, 23, 30), false},
		{"other day", at(26, 22, 30), false},
	} {
		slot, due := sched.dueSlot(tc.now, time.Sunday)
		if due != tc.want {
			t.Errorf("%s: due=%v, want %v", tc.name, due, tc.want)
		}
		if due && !slot.Equal(at(27, 22, 30)) {
			t.Errorf("%s: unexpected slot %v", tc.name, slot)
		}
	}
}

func TestRouteSchedulerStopsOnCancel(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	sched := NewRouteScheduler(nil, config.SchedulerConfig{DayOfWeek: "sun", Hour: 23, Minute: 0}, logger)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := sched.Run(ctx); err != nil {
		t.Fatalf("expected nil on cancelled context, got %v", err)
	}
}
