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

func (r *memNotifRepo) Add(_ context.Context, n *domain.Notification) error {
	r.items = append(r.items, n)
	return nil
}

type memOrdRepo struct {
	uow.OrderRepository
	items map[uuid.UUID]*domain.Order
}

func (r *memOrdRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Order, error) {
	return r.items[id], nil
}

type memClRepo struct {
	uow.ClientRepository
	items map[uuid.UUID]*domain.Client
}

func (r *memClRepo) GetByID(_ context.Context, id uuid.UUID) (*domain.Client, error) {
	return r.items[id], nil
}

type workerUOW struct {
	uow.UnitOfWork
	outbox  *memOutboxRepo
	assigns *memAssignRepo
	notifs  *memNotifRepo
	orders  *memOrdRepo
	clients *memClRepo
}

func (u *workerUOW) Outbox() uow.OutboxRepository { return u.outbox }
func (u *workerUOW) RetailPointAssignments() uow.RetailPointAssignmentRepository {
	return u.assigns
}
func (u *workerUOW) Notifications() uow.NotificationRepository { return u.notifs }
func (u *workerUOW) Orders() uow.OrderRepository               { return u.orders }
func (u *workerUOW) Clients() uow.ClientRepository             { return u.clients }

type workerMgr struct{ u *workerUOW }

func (m *workerMgr) Do(_ context.Context, fn func(uow.UnitOfWork) error) error { return fn(m.u) }

type fakePublisher struct {
	published []*domain.OutboxMessage
	fail      bool
}

func (p *fakePublisher) Publish(_ context.Context, msg *domain.OutboxMessage) error {
	if p.fail {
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

func TestOrderEventsConsumerHandleDelivery(t *testing.T) {
	empID := uuid.New()
	rpID := uuid.New()
	ordID := uuid.New()
	u := &workerUOW{
		assigns: &memAssignRepo{
			byRP: map[uuid.UUID]*domain.RetailPointAssignment{
				rpID: domain.NewRetailPointAssignment(rpID, &empID),
			},
		},
		notifs:  &memNotifRepo{},
		orders:  &memOrdRepo{items: map[uuid.UUID]*domain.Order{}},
		clients: &memClRepo{items: map[uuid.UUID]*domain.Client{}},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	consumer := NewOrderEventsConsumer(nil, &workerMgr{u: u}, nil, nil, logger)

	// Invalid JSON -> error
	if err := consumer.handleDelivery(context.Background(), amqp.Delivery{Body: []byte("{bad")}); err == nil {
		t.Fatal("expected JSON error")
	}

	// Missing retail_point_id -> ignored without error
	if err := consumer.handleDelivery(context.Background(), amqp.Delivery{Body: []byte(`{"order_id":"x"}`)}); err != nil {
		t.Fatalf("expected nil on missing retail_point_id, got %v", err)
	}

	// Valid delivery creates notification for assigned employee
	body, _ := json.Marshal(map[string]any{
		"order_id":        ordID.String(),
		"retail_point_id": rpID.String(),
	})
	if err := consumer.handleDelivery(context.Background(), amqp.Delivery{
		RoutingKey: "order.created",
		Body:       body,
	}); err != nil {
		t.Fatalf("handleDelivery failed: %v", err)
	}
	if len(u.notifs.items) != 1 || u.notifs.items[0].EmployeeID != empID {
		t.Fatalf("expected 1 notification for employee %s, got %+v", empID, u.notifs.items)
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
