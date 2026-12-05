package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/uow"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pgxUnitOfWork struct {
	tx                     pgx.Tx
	warehouses             uow.WarehouseRepository
	categories             uow.CategoryRepository
	products               uow.ProductRepository
	retailPoints           uow.RetailPointRepository
	retailPointMembers     uow.RetailPointMemberRepository
	retailPointAssignments uow.RetailPointAssignmentRepository
	inviteCodes            uow.InviteCodeRepository
	clients                uow.ClientRepository
	employees              uow.EmployeeRepository
	stocks                 uow.StockRepository
	stockTransactions      uow.StockTransactionRepository
	orders                 uow.OrderRepository
	orderItems             uow.OrderItemRepository
	salesReports           uow.SalesReportRepository
	mediaObjects           uow.MediaObjectRepository
	visits                 uow.VisitRepository
	visitMedia             uow.VisitMediaRepository
	visitDebts             uow.VisitDebtRepository
	visitPlans             uow.VisitPlanRepository
	visitPlanItems         uow.VisitPlanItemRepository
	visitScheduleRules     uow.VisitScheduleRuleRepository
	notifications          uow.NotificationRepository
	employeeDevices        uow.EmployeeDeviceRepository
	outbox                 uow.OutboxRepository
	payments               uow.PaymentRepository
}

func newPgxUnitOfWork(tx pgx.Tx) *pgxUnitOfWork {
	return &pgxUnitOfWork{tx: tx}
}

func (u *pgxUnitOfWork) Warehouses() uow.WarehouseRepository {
	if u.warehouses == nil {
		u.warehouses = NewWarehouseRepository(u.tx)
	}
	return u.warehouses
}

func (u *pgxUnitOfWork) Categories() uow.CategoryRepository {
	if u.categories == nil {
		u.categories = NewCategoryRepository(u.tx)
	}
	return u.categories
}

func (u *pgxUnitOfWork) Products() uow.ProductRepository {
	if u.products == nil {
		u.products = NewProductRepository(u.tx)
	}
	return u.products
}

func (u *pgxUnitOfWork) RetailPoints() uow.RetailPointRepository {
	if u.retailPoints == nil {
		u.retailPoints = NewRetailPointRepository(u.tx)
	}
	return u.retailPoints
}

func (u *pgxUnitOfWork) RetailPointMembers() uow.RetailPointMemberRepository {
	if u.retailPointMembers == nil {
		u.retailPointMembers = NewRetailPointMemberRepository(u.tx)
	}
	return u.retailPointMembers
}

func (u *pgxUnitOfWork) RetailPointAssignments() uow.RetailPointAssignmentRepository {
	if u.retailPointAssignments == nil {
		u.retailPointAssignments = NewRetailPointAssignmentRepository(u.tx)
	}
	return u.retailPointAssignments
}

func (u *pgxUnitOfWork) InviteCodes() uow.InviteCodeRepository {
	if u.inviteCodes == nil {
		u.inviteCodes = NewInviteCodeRepository(u.tx)
	}
	return u.inviteCodes
}

func (u *pgxUnitOfWork) Clients() uow.ClientRepository {
	if u.clients == nil {
		u.clients = NewClientRepository(u.tx)
	}
	return u.clients
}

func (u *pgxUnitOfWork) Employees() uow.EmployeeRepository {
	if u.employees == nil {
		u.employees = NewEmployeeRepository(u.tx)
	}
	return u.employees
}

func (u *pgxUnitOfWork) Stocks() uow.StockRepository {
	if u.stocks == nil {
		u.stocks = NewStockRepository(u.tx)
	}
	return u.stocks
}

func (u *pgxUnitOfWork) StockTransactions() uow.StockTransactionRepository {
	if u.stockTransactions == nil {
		u.stockTransactions = NewStockTransactionRepository(u.tx)
	}
	return u.stockTransactions
}

func (u *pgxUnitOfWork) Orders() uow.OrderRepository {
	if u.orders == nil {
		u.orders = NewOrderRepository(u.tx)
	}
	return u.orders
}

func (u *pgxUnitOfWork) OrderItems() uow.OrderItemRepository {
	if u.orderItems == nil {
		u.orderItems = NewOrderItemRepository(u.tx)
	}
	return u.orderItems
}

func (u *pgxUnitOfWork) SalesReports() uow.SalesReportRepository {
	if u.salesReports == nil {
		u.salesReports = NewSalesReportRepository(u.tx)
	}
	return u.salesReports
}

func (u *pgxUnitOfWork) MediaObjects() uow.MediaObjectRepository {
	if u.mediaObjects == nil {
		u.mediaObjects = NewMediaObjectRepository(u.tx)
	}
	return u.mediaObjects
}

func (u *pgxUnitOfWork) Visits() uow.VisitRepository {
	if u.visits == nil {
		u.visits = NewVisitRepository(u.tx)
	}
	return u.visits
}

func (u *pgxUnitOfWork) VisitMedia() uow.VisitMediaRepository {
	if u.visitMedia == nil {
		u.visitMedia = NewVisitMediaRepository(u.tx)
	}
	return u.visitMedia
}

func (u *pgxUnitOfWork) VisitDebts() uow.VisitDebtRepository {
	if u.visitDebts == nil {
		u.visitDebts = NewVisitDebtRepository(u.tx)
	}
	return u.visitDebts
}

func (u *pgxUnitOfWork) VisitPlans() uow.VisitPlanRepository {
	if u.visitPlans == nil {
		u.visitPlans = NewVisitPlanRepository(u.tx)
	}
	return u.visitPlans
}

func (u *pgxUnitOfWork) VisitPlanItems() uow.VisitPlanItemRepository {
	if u.visitPlanItems == nil {
		u.visitPlanItems = NewVisitPlanItemRepository(u.tx)
	}
	return u.visitPlanItems
}

func (u *pgxUnitOfWork) VisitScheduleRules() uow.VisitScheduleRuleRepository {
	if u.visitScheduleRules == nil {
		u.visitScheduleRules = NewVisitScheduleRuleRepository(u.tx)
	}
	return u.visitScheduleRules
}

func (u *pgxUnitOfWork) Notifications() uow.NotificationRepository {
	if u.notifications == nil {
		u.notifications = NewNotificationRepository(u.tx)
	}
	return u.notifications
}

func (u *pgxUnitOfWork) EmployeeDevices() uow.EmployeeDeviceRepository {
	if u.employeeDevices == nil {
		u.employeeDevices = NewEmployeeDeviceRepository(u.tx)
	}
	return u.employeeDevices
}

func (u *pgxUnitOfWork) Outbox() uow.OutboxRepository {
	if u.outbox == nil {
		u.outbox = NewOutboxRepository(u.tx)
	}
	return u.outbox
}

func (u *pgxUnitOfWork) Payments() uow.PaymentRepository {
	if u.payments == nil {
		u.payments = NewPaymentRepository(u.tx)
	}
	return u.payments
}

type UnitOfWorkManager struct {
	pool *pgxpool.Pool
}

func NewUnitOfWorkManager(pool *pgxpool.Pool) *UnitOfWorkManager {
	return &UnitOfWorkManager{pool: pool}
}

func (m *UnitOfWorkManager) Do(ctx context.Context, fn func(uow uow.UnitOfWork) error) (err error) {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		} else if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	work := newPgxUnitOfWork(tx)
	if err = fn(work); err != nil {
		return err
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}

	return nil
}
