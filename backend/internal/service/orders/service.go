package orders

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/metrics"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/catalog"
	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Service struct {
	uowManager            uow.Manager
	stocks                *catalog.Service
	minDeliveryDaysOffset int
	logger                *slog.Logger
}

func NewService(uowManager uow.Manager, stocks *catalog.Service, minDeliveryDaysOffset int, logger *slog.Logger) *Service {
	return &Service{
		uowManager:            uowManager,
		stocks:                stocks,
		minDeliveryDaysOffset: minDeliveryDaysOffset,
		logger:                logger,
	}
}

func (s *Service) CreateOrder(ctx context.Context, dto CreateOrderDTO, actorType domain.TransactionActorType) (*OrderOutputDTO, error) {
	start := time.Now()
	var res *domain.Order
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		wh, err := u.Warehouses().GetByID(ctx, dto.WarehouseID)
		if err != nil {
			return err
		}
		if wh == nil {
			return domain.ErrWarehouseNotFound
		}
		if !wh.IsActive {
			return domain.ErrWarehouseInactive
		}

		if err := validateOrderCreator(ctx, u, dto.CreatedByID); err != nil {
			return err
		}

		rp, err := u.RetailPoints().GetByID(ctx, dto.RetailPointID)
		if err != nil {
			return err
		}
		if rp == nil {
			return domain.ErrRetailPointNotFound
		}
		if !rp.IsActive {
			return domain.ErrRetailPointInactive
		}
		if err := validateOrderAccess(ctx, u, dto, actorType); err != nil {
			return err
		}

		order := domain.NewOrder(dto.WarehouseID, dto.CreatedByID, dto.RetailPointID, dto.SourceVisitID)
		if dto.PaymentMethod != nil && *dto.PaymentMethod != "" {
			order.PaymentMethod = *dto.PaymentMethod
		}

		prodIDs := make([]uuid.UUID, 0, len(dto.Items))
		for _, it := range dto.Items {
			prodIDs = append(prodIDs, it.ProductID)
		}
		prods, err := u.Products().ListByIDs(ctx, prodIDs)
		if err != nil {
			return err
		}
		prodMap := make(map[uuid.UUID]*domain.Product, len(prods))
		for _, p := range prods {
			prodMap[p.ID] = p
		}

		batchItems := make([]catalog.StockBatchItemDTO, 0, len(dto.Items))
		for _, it := range dto.Items {
			p, ok := prodMap[it.ProductID]
			if !ok {
				return domain.ErrProductNotFound
			}
			if !p.IsActive {
				return domain.ErrProductInactive
			}
			vol := p.Volume.Mul(decimal.NewFromInt(int64(it.Quantity)))
			oi, err := domain.NewOrderItem(order.ID, p.ID, it.Quantity, p.Price, vol)
			if err != nil {
				return err
			}
			if err := order.AddItem(oi); err != nil {
				return err
			}
			batchItems = append(batchItems, catalog.StockBatchItemDTO{
				ProductID: p.ID,
				Quantity:  it.Quantity,
			})
		}

		if err := s.stocks.ReserveStocksBatchInTx(ctx, u, catalog.StockBatchOperationDTO{
			WarehouseID:   dto.WarehouseID,
			Items:         batchItems,
			ActorType:     actorType,
			ReferenceType: domain.StockRefOrder,
			ReferenceID:   order.ID,
			CreatedByID:   &dto.CreatedByID,
		}); err != nil {
			return err
		}

		if err := u.Orders().Add(ctx, order); err != nil {
			return err
		}
		for _, oi := range order.Items {
			if err := u.OrderItems().Add(ctx, oi); err != nil {
				return err
			}
		}

		msg := newOrderEvent(domain.OrderEventCreated, order, nil)
		if err := u.Outbox().Add(ctx, msg); err != nil {
			return err
		}

		res = order
		return u.Orders().Hydrate(ctx, []*domain.Order{order})
	})
	metrics.ObserveOperation("order", "create", start, err)
	return toOutputOrderDTO(res), err
}

func validateOrderCreator(ctx context.Context, u uow.UnitOfWork, creatorID uuid.UUID) error {
	client, err := u.Clients().GetByID(ctx, creatorID)
	if err != nil {
		return err
	}
	if client != nil {
		if !client.IsActive {
			return domain.ErrUserNotActive
		}
		return nil
	}

	employee, err := u.Employees().GetByID(ctx, creatorID)
	if err != nil {
		return err
	}
	if employee == nil {
		return domain.ErrUserNotFound
	}
	if !employee.IsActive {
		return domain.ErrUserNotActive
	}
	return nil
}

func validateOrderAccess(ctx context.Context, u uow.UnitOfWork, dto CreateOrderDTO, actorType domain.TransactionActorType) error {
	if actorType == domain.ActorClient {
		if dto.SourceVisitID != nil {
			return domain.ErrForbidden
		}
		isMember, err := u.RetailPointMembers().Exists(ctx, dto.RetailPointID, dto.CreatedByID)
		if err != nil {
			return err
		}
		if !isMember {
			return domain.ErrForbidden
		}
		return nil
	}
	if dto.SourceVisitID == nil {
		return nil
	}
	visit, err := u.Visits().GetByID(ctx, *dto.SourceVisitID)
	if err != nil {
		return err
	}
	if visit == nil {
		return domain.ErrVisitNotFound
	}
	if visit.EmployeeID != dto.CreatedByID {
		return domain.ErrForbidden
	}
	if visit.RetailPointID != dto.RetailPointID {
		return fmt.Errorf("%w: source visit does not match retail point", domain.ErrValidation)
	}
	return nil
}

func (s *Service) GetOrder(ctx context.Context, id uuid.UUID) (*OrderOutputDTO, error) {
	return s.getOrder(ctx, id, nil)
}

func (s *Service) GetOrderForClient(ctx context.Context, id, clientID uuid.UUID) (*OrderOutputDTO, error) {
	return s.getOrder(ctx, id, &clientID)
}

func (s *Service) getOrder(ctx context.Context, id uuid.UUID, clientID *uuid.UUID) (*OrderOutputDTO, error) {
	var res *domain.Order
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		o, err := u.Orders().GetByIDHydrated(ctx, id)
		if err != nil {
			return err
		}
		if o == nil {
			return domain.ErrOrderNotFound
		}
		if clientID != nil {
			if err := ensureClientAccess(ctx, u, o, *clientID); err != nil {
				return err
			}
		}
		res = o
		return nil
	})
	return toOutputOrderDTO(res), err
}

func (s *Service) ListOrders(ctx context.Context, statuses []domain.OrderStatus, limit, offset int) ([]*OrderOutputDTO, error) {
	var res []*domain.Order
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Orders().List(ctx, statuses, limit, offset)
		if err != nil {
			return err
		}
		res = list
		return u.Orders().Hydrate(ctx, list)
	})
	if err != nil {
		return nil, err
	}
	return toOutputOrderDTOs(res), nil
}

func (s *Service) ListOrdersByClient(ctx context.Context, clientID uuid.UUID, statuses []domain.OrderStatus) ([]*OrderOutputDTO, error) {
	var res []*domain.Order
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Orders().ListByClient(ctx, clientID, statuses)
		if err != nil {
			return err
		}
		res = list
		return u.Orders().Hydrate(ctx, list)
	})
	if err != nil {
		return nil, err
	}
	return toOutputOrderDTOs(res), nil
}

func (s *Service) ListOrdersByRetailPoint(ctx context.Context, retailPointID uuid.UUID, statuses []domain.OrderStatus) ([]*OrderOutputDTO, error) {
	var res []*domain.Order
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		list, err := u.Orders().ListByRetailPoint(ctx, retailPointID, statuses)
		if err != nil {
			return err
		}
		res = list
		return u.Orders().Hydrate(ctx, list)
	})
	if err != nil {
		return nil, err
	}
	return toOutputOrderDTOs(res), nil
}

func (s *Service) ListOrdersByClientRetailPoint(ctx context.Context, clientID uuid.UUID, statuses []domain.OrderStatus) ([]*OrderOutputDTO, error) {
	var res []*domain.Order
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		memberships, err := u.RetailPointMembers().GetByClientID(ctx, clientID)
		if err != nil {
			return err
		}
		if len(memberships) == 0 {
			res = []*domain.Order{}
			return nil
		}
		rpIDs := make([]uuid.UUID, 0, len(memberships))
		for _, m := range memberships {
			rpIDs = append(rpIDs, m.RetailPointID)
		}
		list, err := u.Orders().ListByRetailPoints(ctx, rpIDs, statuses)
		if err != nil {
			return err
		}
		res = list
		return u.Orders().Hydrate(ctx, list)
	})
	if err != nil {
		return nil, err
	}
	return toOutputOrderDTOs(res), nil
}

func (s *Service) GetCountsByStatus(ctx context.Context) (map[domain.OrderStatus]int, error) {
	res := map[domain.OrderStatus]int{
		domain.OrderStatusPending:         0,
		domain.OrderStatusConfirmed:       0,
		domain.OrderStatusAssemblyStarted: 0,
		domain.OrderStatusAssembled:       0,
		domain.OrderStatusLoaded:          0,
		domain.OrderStatusShipped:         0,
		domain.OrderStatusDelivered:       0,
		domain.OrderStatusCancelled:       0,
	}
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		counts, err := u.Orders().GetCountsByStatus(ctx)
		if err != nil {
			return err
		}
		for status, count := range counts {
			res[status] = count
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func (s *Service) CancelOrderForClient(ctx context.Context, orderID, clientID uuid.UUID) (*OrderOutputDTO, error) {
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		o, err := u.Orders().GetByID(ctx, orderID)
		if err != nil {
			return err
		}
		if o == nil {
			return domain.ErrOrderNotFound
		}
		return ensureClientAccess(ctx, u, o, clientID)
	})
	if err != nil {
		return nil, err
	}
	return s.TransitionOrderStatus(ctx, orderID, clientID, "cancel", nil)
}

func ensureClientAccess(ctx context.Context, u uow.UnitOfWork, o *domain.Order, clientID uuid.UUID) error {
	if o.CreatedByID == clientID {
		return nil
	}
	isMember, err := u.RetailPointMembers().Exists(ctx, o.RetailPointID, clientID)
	if err != nil {
		return err
	}
	if !isMember {
		return domain.ErrForbidden
	}
	return nil
}

func (s *Service) LoadTodayOrders(ctx context.Context, employeeID uuid.UUID) ([]*OrderOutputDTO, error) {
	var res []*domain.Order
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		today := domain.BusinessDay(time.Now())
		plan, err := u.VisitPlans().GetByEmployeeAndDate(ctx, employeeID, today)
		if err != nil {
			return err
		}
		if plan == nil {
			res = []*domain.Order{}
			return nil
		}
		list, err := u.Orders().ListByPlannedVisit(ctx, plan.ID, []domain.OrderStatus{domain.OrderStatusAssembled})
		if err != nil {
			return err
		}
		for _, o := range list {
			if err := o.Load(); err != nil {
				return err
			}
			if err := u.Orders().Update(ctx, o); err != nil {
				return err
			}
			msg := newOrderEvent(domain.OrderEventLoaded, o, map[string]any{"employee_id": employeeID.String()})
			if err := u.Outbox().Add(ctx, msg); err != nil {
				return err
			}
		}
		res = list
		return u.Orders().Hydrate(ctx, list)
	})
	if err != nil {
		return nil, err
	}
	return toOutputOrderDTOs(res), nil
}

func (s *Service) TransitionOrderStatus(
	ctx context.Context,
	orderID uuid.UUID,
	actorID uuid.UUID,
	action string,
	visitID *uuid.UUID,
) (*OrderOutputDTO, error) {
	start := time.Now()
	var res *domain.Order
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		o, err := u.Orders().GetByIDHydrated(ctx, orderID)
		if err != nil {
			return err
		}
		if o == nil {
			return domain.ErrOrderNotFound
		}

		var eventType domain.OrderEventType
		switch action {
		case "confirm":
			if err := o.Confirm(visitID); err != nil {
				return err
			}
			if visitID == nil {
				if err := s.assignToNextVisit(ctx, u, o); err != nil {
					return err
				}
			}
			eventType = domain.OrderEventConfirmed
		case "start_assembly":
			if err := o.StartAssembly(); err != nil {
				return err
			}
			eventType = domain.OrderEventAssemblyStarted
		case "complete_assembly":
			if err := o.CompleteAssembly(); err != nil {
				return err
			}
			eventType = domain.OrderEventAssembled
		case "load":
			if err := o.Load(); err != nil {
				return err
			}
			eventType = domain.OrderEventLoaded
		case "ship":
			if err := o.Ship(); err != nil {
				return err
			}
			eventType = domain.OrderEventTakenByAgent
		case "deliver":
			deliveryVisitID, err := resolveDeliveryVisit(ctx, u, o, actorID, visitID)
			if err != nil {
				return err
			}
			if err := o.Deliver(deliveryVisitID); err != nil {
				return err
			}
			if err := detachMismatchedPlan(ctx, u, o, deliveryVisitID); err != nil {
				return err
			}
			batchItems := make([]catalog.StockBatchItemDTO, 0, len(o.Items))
			for _, it := range o.Items {
				batchItems = append(batchItems, catalog.StockBatchItemDTO{ProductID: it.ProductID, Quantity: it.Quantity})
			}
			if err := s.stocks.SellReservedBatchInTx(ctx, u, catalog.StockBatchOperationDTO{
				WarehouseID:   o.WarehouseID,
				Items:         batchItems,
				ActorType:     domain.ActorEmployee,
				ReferenceType: domain.StockRefOrder,
				ReferenceID:   o.ID,
				CreatedByID:   &actorID,
			}); err != nil {
				return err
			}
			eventType = domain.OrderEventDelivered
		case "cancel":
			if err := o.Cancel(); err != nil {
				return err
			}
			batchItems := make([]catalog.StockBatchItemDTO, 0, len(o.Items))
			for _, it := range o.Items {
				batchItems = append(batchItems, catalog.StockBatchItemDTO{ProductID: it.ProductID, Quantity: it.Quantity})
			}
			if err := s.stocks.ReleaseReservationBatchInTx(ctx, u, catalog.StockBatchOperationDTO{
				WarehouseID:   o.WarehouseID,
				Items:         batchItems,
				ActorType:     domain.ActorEmployee,
				ReferenceType: domain.StockRefOrder,
				ReferenceID:   o.ID,
				CreatedByID:   &actorID,
			}); err != nil {
				return err
			}
			eventType = domain.OrderEventCancelled
		default:
			return fmt.Errorf("%w: unknown action '%s'", domain.ErrInvalidOrderStatus, action)
		}

		if err := u.Orders().Update(ctx, o); err != nil {
			return err
		}

		var extra map[string]any
		if eventType != domain.OrderEventCancelled {
			extra = map[string]any{"employee_id": actorID.String()}
		}
		msg := newOrderEvent(eventType, o, extra)
		if err := u.Outbox().Add(ctx, msg); err != nil {
			return err
		}
		res = o
		return u.Orders().Hydrate(ctx, []*domain.Order{o})
	})
	metrics.ObserveOperation("order", action, start, err)
	return toOutputOrderDTO(res), err
}

func (s *Service) MarkOrderPaid(ctx context.Context, orderID uuid.UUID, ref *string) (*OrderOutputDTO, error) {
	start := time.Now()
	var res *domain.Order
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		o, err := u.Orders().GetByIDHydrated(ctx, orderID)
		if err != nil {
			return err
		}
		if o == nil {
			return domain.ErrOrderNotFound
		}
		if o.PaymentStatus == domain.PaymentStatusPaid {
			res = o
			return nil
		}
		o.MarkPaid(nil, ref, time.Now().UTC())
		if err := u.Orders().Update(ctx, o); err != nil {
			return err
		}
		res = o
		return nil
	})
	metrics.ObserveOperation("order", "mark_paid", start, err)
	return toOutputOrderDTO(res), err
}

// --- B2C Integration ---

func (s *Service) B2CCheckStocks(ctx context.Context, warehouseID uuid.UUID, skus []string) (*B2CStockCheckResult, error) {
	var res *B2CStockCheckResult
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		wh, err := u.Warehouses().GetByID(ctx, warehouseID)
		if err != nil {
			return err
		}
		if wh == nil {
			return domain.ErrWarehouseNotFound
		}
		if !wh.IsActive {
			return domain.ErrWarehouseInactive
		}

		prods, err := u.Products().ListBySKUs(ctx, skus)
		if err != nil {
			return err
		}
		prodIDs := make([]uuid.UUID, 0, len(prods))
		for _, p := range prods {
			prodIDs = append(prodIDs, p.ID)
		}
		stocks, err := u.Stocks().ListByWarehouseAndProducts(ctx, warehouseID, prodIDs)
		if err != nil {
			return err
		}
		stMap := make(map[uuid.UUID]*domain.Stock, len(stocks))
		for _, st := range stocks {
			stMap[st.ProductID] = st
		}

		items := make([]B2CProductStock, 0, len(prods))
		for _, p := range prods {
			avail := 0
			if st, ok := stMap[p.ID]; ok {
				if a := st.AvailableQuantity(); a > 0 {
					avail = a
				}
			}
			sku := ""
			if p.SKU != nil {
				sku = *p.SKU
			}
			items = append(items, B2CProductStock{
				SKU:               sku,
				ProductID:         p.ID,
				Name:              p.Name,
				Price:             p.Price,
				AvailableQuantity: avail,
			})
		}
		res = &B2CStockCheckResult{WarehouseID: warehouseID, Items: items}
		return nil
	})
	return res, err
}

func (s *Service) B2CReserveStocks(ctx context.Context, warehouseID, referenceID uuid.UUID, items []B2CSKUItem) (*B2CStockOpResult, error) {
	var res *B2CStockOpResult
	var skuToProd map[string]*domain.Product

	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		wh, err := u.Warehouses().GetByID(ctx, warehouseID)
		if err != nil {
			return err
		}
		if wh == nil {
			return domain.ErrWarehouseNotFound
		}
		if !wh.IsActive {
			return domain.ErrWarehouseInactive
		}

		if err := u.StockTransactions().AcquireReferenceLock(ctx, referenceID); err != nil {
			return err
		}

		existingTxs, err := u.StockTransactions().ListByReference(ctx, referenceID)
		if err != nil {
			return err
		}
		for _, tx := range existingTxs {
			if tx.TransactionType == domain.StockTxReservation {
				res = &B2CStockOpResult{
					Status:      "success",
					Message:     "Already reserved (idempotent request)",
					ReferenceID: referenceID,
					WarehouseID: warehouseID,
				}
				return nil
			}
		}
		for _, tx := range existingTxs {
			if tx.TransactionType == domain.StockTxCancelReservation || tx.TransactionType == domain.StockTxSale {
				return fmt.Errorf("%w: order '%s' is already closed or cancelled", domain.ErrInvalidOrderState, referenceID)
			}
		}

		skus := make([]string, 0, len(items))
		for _, it := range items {
			skus = append(skus, it.SKU)
		}
		prods, err := u.Products().ListBySKUs(ctx, skus)
		if err != nil {
			return err
		}
		skuToProd = make(map[string]*domain.Product, len(prods))
		for _, p := range prods {
			if p.SKU != nil {
				skuToProd[*p.SKU] = p
			}
		}
		var missing []string
		for _, sku := range skus {
			if _, ok := skuToProd[sku]; !ok {
				missing = append(missing, sku)
			}
		}
		if len(missing) > 0 {
			sort.Strings(missing)
			return fmt.Errorf("%w: products not found for SKUs: %v", domain.ErrProductNotFound, missing)
		}

		batchItems := make([]catalog.StockBatchItemDTO, 0, len(items))
		for _, it := range items {
			batchItems = append(batchItems, catalog.StockBatchItemDTO{
				ProductID: skuToProd[it.SKU].ID,
				Quantity:  it.Quantity,
			})
		}

		if err := s.stocks.ReserveStocksBatchInTx(ctx, u, catalog.StockBatchOperationDTO{
			WarehouseID:   warehouseID,
			Items:         batchItems,
			ActorType:     domain.ActorSystem,
			ReferenceType: domain.StockRefOrder,
			ReferenceID:   referenceID,
		}); err != nil {
			return err
		}

		res = &B2CStockOpResult{
			Status:      "success",
			Message:     "Stocks reserved successfully",
			ReferenceID: referenceID,
			WarehouseID: warehouseID,
		}
		return nil
	})

	if err != nil && (errors.Is(err, domain.ErrInsufficientStock) || errors.Is(err, domain.ErrStockNotFound)) && len(skuToProd) > 0 {
		// Build detailed B2CInsufficientStockError
		var insufficient []domain.InsufficientStockItem
		_ = s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
			prodIDs := make([]uuid.UUID, 0, len(items))
			for _, it := range items {
				if p, ok := skuToProd[it.SKU]; ok {
					prodIDs = append(prodIDs, p.ID)
				}
			}
			stocks, err2 := u.Stocks().ListByWarehouseAndProducts(ctx, warehouseID, prodIDs)
			if err2 != nil {
				return err2
			}
			stMap := make(map[uuid.UUID]*domain.Stock, len(stocks))
			for _, st := range stocks {
				stMap[st.ProductID] = st
			}
			for _, it := range items {
				p := skuToProd[it.SKU]
				avail := 0
				if st, ok := stMap[p.ID]; ok {
					avail = st.AvailableQuantity()
				}
				if avail < it.Quantity {
					insufficient = append(insufficient, domain.InsufficientStockItem{
						SKU:       it.SKU,
						Requested: it.Quantity,
						Available: avail,
					})
				}
			}
			return nil
		})
		if len(insufficient) > 0 {
			first := insufficient[0]
			return nil, &domain.B2CInsufficientStockError{
				Message:   err.Error(),
				SKU:       &first.SKU,
				Requested: &first.Requested,
				Available: &first.Available,
				Items:     insufficient,
			}
		}
	}

	return res, err
}

func (s *Service) B2CCommitStocks(ctx context.Context, warehouseID, referenceID uuid.UUID, items []B2CSKUItem) (*B2CStockOpResult, error) {
	return s.b2cFinalize(ctx, warehouseID, referenceID, items, true)
}

func (s *Service) B2CReleaseStocks(ctx context.Context, warehouseID, referenceID uuid.UUID, items []B2CSKUItem) (*B2CStockOpResult, error) {
	return s.b2cFinalize(ctx, warehouseID, referenceID, items, false)
}

func (s *Service) b2cFinalize(ctx context.Context, warehouseID, referenceID uuid.UUID, items []B2CSKUItem, commit bool) (*B2CStockOpResult, error) {
	var res *B2CStockOpResult
	err := s.uowManager.Do(ctx, func(u uow.UnitOfWork) error {
		wh, err := u.Warehouses().GetByID(ctx, warehouseID)
		if err != nil {
			return err
		}
		if wh == nil {
			return domain.ErrWarehouseNotFound
		}

		if err := u.StockTransactions().AcquireReferenceLock(ctx, referenceID); err != nil {
			return err
		}

		existingTxs, err := u.StockTransactions().ListByReference(ctx, referenceID)
		if err != nil {
			return err
		}
		hasReservation := false
		reserved := make(map[uuid.UUID]int)
		for _, tx := range existingTxs {
			if tx.TransactionType == domain.StockTxReservation {
				hasReservation = true
				if tx.WarehouseID == warehouseID {
					reserved[tx.ProductID] -= tx.QuantityDelta
				}
			}
			if commit && tx.TransactionType == domain.StockTxSale {
				res = &B2CStockOpResult{Status: "success", Message: "Already committed (idempotent request)", ReferenceID: referenceID, WarehouseID: warehouseID}
				return nil
			}
			if !commit && tx.TransactionType == domain.StockTxCancelReservation {
				res = &B2CStockOpResult{Status: "success", Message: "Already released (idempotent request)", ReferenceID: referenceID, WarehouseID: warehouseID}
				return nil
			}
			if commit && tx.TransactionType == domain.StockTxCancelReservation {
				return fmt.Errorf("%w: reservation already cancelled", domain.ErrInvalidOrderState)
			}
			if !commit && tx.TransactionType == domain.StockTxSale {
				return fmt.Errorf("%w: reservation already sold", domain.ErrInvalidOrderState)
			}
		}
		if !hasReservation {
			return domain.ErrReservationNotFound
		}

		skus := make([]string, 0, len(items))
		for _, it := range items {
			skus = append(skus, it.SKU)
		}
		prods, err := u.Products().ListBySKUs(ctx, skus)
		if err != nil {
			return err
		}
		skuToProd := make(map[string]*domain.Product, len(prods))
		for _, p := range prods {
			if p.SKU != nil {
				skuToProd[*p.SKU] = p
			}
		}
		batchItems := make([]catalog.StockBatchItemDTO, 0, len(items))
		for _, it := range items {
			p, ok := skuToProd[it.SKU]
			if !ok {
				return domain.ErrProductNotFound
			}
			if reserved[p.ID] < it.Quantity {
				return fmt.Errorf("%w: '%s' exceeds the reservation of order '%s'", domain.ErrInvalidOrderState, it.SKU, referenceID)
			}
			reserved[p.ID] -= it.Quantity
			batchItems = append(batchItems, catalog.StockBatchItemDTO{ProductID: p.ID, Quantity: it.Quantity})
		}

		opDTO := catalog.StockBatchOperationDTO{
			WarehouseID:   warehouseID,
			Items:         batchItems,
			ActorType:     domain.ActorSystem,
			ReferenceType: domain.StockRefOrder,
			ReferenceID:   referenceID,
		}
		if commit {
			if err := s.stocks.SellReservedBatchInTx(ctx, u, opDTO); err != nil {
				return err
			}
			res = &B2CStockOpResult{Status: "success", Message: "Stocks committed successfully", ReferenceID: referenceID, WarehouseID: warehouseID}
		} else {
			if err := s.stocks.ReleaseReservationBatchInTx(ctx, u, opDTO); err != nil {
				return err
			}
			res = &B2CStockOpResult{Status: "success", Message: "Reservation released successfully", ReferenceID: referenceID, WarehouseID: warehouseID}
		}
		return nil
	})
	return res, err
}
