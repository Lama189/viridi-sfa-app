package uow

import (
	"context"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type UnitOfWork interface {
	Warehouses() WarehouseRepository
	Categories() CategoryRepository
	Products() ProductRepository
	RetailPoints() RetailPointRepository
	RetailPointMembers() RetailPointMemberRepository
	RetailPointAssignments() RetailPointAssignmentRepository
	InviteCodes() InviteCodeRepository
	Clients() ClientRepository
	Employees() EmployeeRepository
	Stocks() StockRepository
	StockTransactions() StockTransactionRepository
	Orders() OrderRepository
	OrderItems() OrderItemRepository
	SalesReports() SalesReportRepository
	MediaObjects() MediaObjectRepository
	Visits() VisitRepository
	VisitMedia() VisitMediaRepository
	VisitDebts() VisitDebtRepository
	VisitPlans() VisitPlanRepository
	VisitPlanItems() VisitPlanItemRepository
	VisitScheduleRules() VisitScheduleRuleRepository
	Notifications() NotificationRepository
	EmployeeDevices() EmployeeDeviceRepository
	Outbox() OutboxRepository
	Payments() PaymentRepository
}

type Manager interface {
	Do(ctx context.Context, fn func(uow UnitOfWork) error) error
}

// Read models returned by specialized queries

type RetailPointDebtor struct {
	RetailPoint *domain.RetailPointShort `json:"retail_point"`
	TotalDebt   decimal.Decimal          `json:"total_debt"`
	DebtsCount  int                      `json:"debts_count"`
	Debts       []*domain.VisitDebt      `json:"debts"`
}

type StockSummary struct {
	Warehouse         *domain.WarehouseShort `json:"warehouse"`
	Quantity          int                    `json:"quantity"`
	ReservedQuantity  int                    `json:"reserved_quantity"`
	AvailableQuantity int                    `json:"available_quantity"`
}

type ProductWithStock struct {
	ID         uuid.UUID        `json:"id"`
	Name       string           `json:"name"`
	SKU        *string          `json:"sku,omitempty"`
	Price      decimal.Decimal  `json:"price"`
	Volume     decimal.Decimal  `json:"volume"`
	Weight     decimal.Decimal  `json:"weight"`
	ItemsInBox int              `json:"items_in_box"`
	Category   *domain.Category `json:"category"`
	PhotoID    *uuid.UUID       `json:"photo_id,omitempty"`
	Stock      *StockSummary    `json:"stock,omitempty"`
}

// Repository interfaces

type EmployeeRepository interface {
	Add(ctx context.Context, employee *domain.Employee) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Employee, error)
	GetByPhone(ctx context.Context, phone string) (*domain.Employee, error)
	ExistsByPhone(ctx context.Context, phone string) (bool, error)
	ListAll(ctx context.Context, role *domain.EmployeeRole, onlyActive *bool) ([]*domain.Employee, error)
	Update(ctx context.Context, employee *domain.Employee) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type ClientRepository interface {
	Add(ctx context.Context, client *domain.Client) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Client, error)
	GetByPhone(ctx context.Context, phone string) (*domain.Client, error)
	GetByTelegramChatID(ctx context.Context, telegramChatID int64) (*domain.Client, error)
	ExistsByPhone(ctx context.Context, phone string) (bool, error)
	ListAll(ctx context.Context, onlyActive bool) ([]*domain.Client, error)
	Update(ctx context.Context, client *domain.Client) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type EmployeeDeviceRepository interface {
	AddOrUpdate(ctx context.Context, device *domain.EmployeeDevice) error
	ListByEmployee(ctx context.Context, employeeID uuid.UUID) ([]*domain.EmployeeDevice, error)
	DeleteByToken(ctx context.Context, fcmToken string) error
	DeleteByTokens(ctx context.Context, tokens []string) error
	DeleteByEmployee(ctx context.Context, employeeID uuid.UUID) error
}

type WarehouseRepository interface {
	Add(ctx context.Context, warehouse *domain.Warehouse) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Warehouse, error)
	ExistsByName(ctx context.Context, name string) (bool, error)
	List(ctx context.Context, isActive *bool) ([]*domain.Warehouse, error)
	Update(ctx context.Context, warehouse *domain.Warehouse) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type CategoryRepository interface {
	Add(ctx context.Context, category *domain.Category) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Category, error)
	ExistsByName(ctx context.Context, name string) (bool, error)
	ListAll(ctx context.Context, onlyActive bool) ([]*domain.Category, error)
	Update(ctx context.Context, category *domain.Category) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type ProductRepository interface {
	Add(ctx context.Context, product *domain.Product) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Product, error)
	GetBySKU(ctx context.Context, sku string) (*domain.Product, error)
	ExistsByName(ctx context.Context, name string) (bool, error)
	ListBySKUs(ctx context.Context, skus []string) ([]*domain.Product, error)
	ListByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Product, error)
	ListAll(ctx context.Context, onlyActive bool) ([]*domain.Product, error)
	Update(ctx context.Context, product *domain.Product) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type StockRepository interface {
	Add(ctx context.Context, stock *domain.Stock) error
	Get(ctx context.Context, warehouseID, productID uuid.UUID) (*domain.Stock, error)
	GetForUpdate(ctx context.Context, warehouseID, productID uuid.UUID) (*domain.Stock, error)
	GetManyForUpdate(ctx context.Context, warehouseID uuid.UUID, productIDs []uuid.UUID) ([]*domain.Stock, error)
	Exists(ctx context.Context, warehouseID, productID uuid.UUID) (bool, error)
	ListByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]*domain.Stock, error)
	ListByWarehouseAndProducts(ctx context.Context, warehouseID uuid.UUID, productIDs []uuid.UUID) ([]*domain.Stock, error)
	GetStocksByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]*ProductWithStock, error)
	Update(ctx context.Context, stock *domain.Stock) error
	Delete(ctx context.Context, warehouseID, productID uuid.UUID) error
}

type StockTransactionRepository interface {
	Add(ctx context.Context, tx *domain.StockTransaction) error
	AcquireReferenceLock(ctx context.Context, referenceID uuid.UUID) error
	ListByReference(ctx context.Context, referenceID uuid.UUID) ([]*domain.StockTransaction, error)
	ListByProduct(ctx context.Context, productID uuid.UUID) ([]*domain.StockTransaction, error)
	ListByWarehouse(ctx context.Context, warehouseID uuid.UUID) ([]*domain.StockTransaction, error)
	ListAll(ctx context.Context) ([]*domain.StockTransaction, error)
}

type MediaObjectRepository interface {
	Add(ctx context.Context, media *domain.MediaFile) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.MediaFile, error)
	Exists(ctx context.Context, id uuid.UUID) (bool, error)
	Update(ctx context.Context, media *domain.MediaFile) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type RetailPointRepository interface {
	Add(ctx context.Context, rp *domain.RetailPoint) error
	AddMany(ctx context.Context, rps []*domain.RetailPoint) error
	FindExistingByIdentity(ctx context.Context, identities []domain.RetailPointIdentity) (map[domain.RetailPointIdentity]uuid.UUID, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.RetailPoint, error)
	GetDetailsByID(ctx context.Context, id uuid.UUID) (*domain.RetailPointDetails, error)
	ListAll(ctx context.Context, onlyActive bool) ([]*domain.RetailPoint, error)
	ListByEmployee(ctx context.Context, employeeID uuid.UUID, onlyActive bool) ([]*domain.RetailPoint, error)
	ListByEmployeeAndWeekday(ctx context.Context, employeeID uuid.UUID, weekday domain.Weekday, onlyActive bool) ([]*domain.RetailPoint, error)
	ListByEmployeeAndPlanDate(ctx context.Context, employeeID uuid.UUID, planDate time.Time, onlyActive bool) ([]*domain.RetailPoint, error)
	ListPaginated(ctx context.Context, onlyActive bool, limit, offset int) ([]*domain.RetailPoint, error)
	ListDebtors(ctx context.Context, employeeID *uuid.UUID, limit, offset int) ([]*RetailPointDebtor, error)
	ListByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.RetailPoint, error)
	Update(ctx context.Context, rp *domain.RetailPoint) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type RetailPointAssignmentRepository interface {
	Add(ctx context.Context, assignment *domain.RetailPointAssignment) error
	AddMany(ctx context.Context, assignments []*domain.RetailPointAssignment) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.RetailPointAssignment, error)
	GetByRetailPointID(ctx context.Context, retailPointID uuid.UUID) (*domain.RetailPointAssignment, error)
	ListByEmployeeID(ctx context.Context, employeeID uuid.UUID) ([]*domain.RetailPointAssignment, error)
	ExistsByRetailPointID(ctx context.Context, retailPointID uuid.UUID) (bool, error)
	Update(ctx context.Context, assignment *domain.RetailPointAssignment) error
	Delete(ctx context.Context, id uuid.UUID) error
	ClearEmployeeAssignments(ctx context.Context, retailPointIDs []uuid.UUID) error
}

type RetailPointMemberRepository interface {
	Add(ctx context.Context, member *domain.RetailPointMember) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.RetailPointMember, error)
	GetByTelegramID(ctx context.Context, telegramID int64) (*domain.RetailPointMember, error)
	GetByClientID(ctx context.Context, clientID uuid.UUID) ([]*domain.RetailPointMember, error)
	GetByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*domain.RetailPointMember, error)
	GetByRetailPointAndClient(ctx context.Context, retailPointID, clientID uuid.UUID) (*domain.RetailPointMember, error)
	Exists(ctx context.Context, retailPointID, clientID uuid.UUID) (bool, error)
	Update(ctx context.Context, member *domain.RetailPointMember) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type InviteCodeRepository interface {
	Add(ctx context.Context, code *domain.ClientInviteCode) error
	AddMany(ctx context.Context, codes []*domain.ClientInviteCode) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.ClientInviteCode, error)
	GetByRetailPoint(ctx context.Context, retailPointID uuid.UUID) (*domain.ClientInviteCode, error)
	GetByCodeHash(ctx context.Context, codeHash string) (*domain.ClientInviteCode, error)
	Exists(ctx context.Context, retailPointID uuid.UUID, codeHash string) (bool, error)
	Update(ctx context.Context, code *domain.ClientInviteCode) error
}

type OrderRepository interface {
	Add(ctx context.Context, order *domain.Order) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Order, error)
	GetByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.Order, error)
	GetByIDHydrated(ctx context.Context, id uuid.UUID) (*domain.Order, error)
	Hydrate(ctx context.Context, orders []*domain.Order) error
	List(ctx context.Context, statuses []domain.OrderStatus, limit, offset int) ([]*domain.Order, error)
	ListByClient(ctx context.Context, clientID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error)
	ExistsByCreator(ctx context.Context, creatorID uuid.UUID) (bool, error)
	ListByRetailPoint(ctx context.Context, retailPointID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error)
	ListByRetailPoints(ctx context.Context, retailPointIDs []uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error)
	ListByPlannedVisit(ctx context.Context, plannedVisitID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error)
	ListBySourceVisit(ctx context.Context, sourceVisitID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error)
	ListByActualVisit(ctx context.Context, actualVisitID uuid.UUID, statuses []domain.OrderStatus) ([]*domain.Order, error)
	Update(ctx context.Context, order *domain.Order) error
	Delete(ctx context.Context, id uuid.UUID) error
	GetStatisticsByEmployeeAndDate(ctx context.Context, employeeID uuid.UUID, targetDate time.Time) (int, decimal.Decimal, error)
	GetCountsByStatus(ctx context.Context) (map[domain.OrderStatus]int, error)
}

type OrderItemRepository interface {
	Add(ctx context.Context, item *domain.OrderItem) error
	ListByOrder(ctx context.Context, orderID uuid.UUID) ([]*domain.OrderItem, error)
	DeleteByOrder(ctx context.Context, orderID uuid.UUID) error
}

type SalesReportRepository interface {
	GetAgentDailyReport(ctx context.Context, agentID *uuid.UUID, dateFrom, dateTo time.Time) (*domain.DailyReport, error)
}

type VisitRepository interface {
	Add(ctx context.Context, visit *domain.Visit) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Visit, error)
	GetDetailsByID(ctx context.Context, id uuid.UUID) (*domain.VisitDetails, error)
	ListByEmployee(ctx context.Context, employeeID uuid.UUID, active bool, limit int) ([]*domain.Visit, error)
	ListByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*domain.Visit, error)
	List(ctx context.Context, employeeID, retailPointID *uuid.UUID, status *domain.VisitStatus) ([]*domain.Visit, error)
	Update(ctx context.Context, visit *domain.Visit) error
	Delete(ctx context.Context, id uuid.UUID) error
	CountCompletedByPlan(ctx context.Context, planID, employeeID uuid.UUID) (int, error)
}

type VisitDebtRepository interface {
	Add(ctx context.Context, debt *domain.VisitDebt) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.VisitDebt, error)
	ListByVisit(ctx context.Context, visitID uuid.UUID) ([]*domain.VisitDebt, error)
	ListByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*domain.VisitDebt, error)
	Update(ctx context.Context, debt *domain.VisitDebt) error
	Delete(ctx context.Context, id uuid.UUID) error
	CountByEmployeeAndDate(ctx context.Context, employeeID uuid.UUID, targetDate time.Time) (int, error)
}

type VisitMediaRepository interface {
	Add(ctx context.Context, vm *domain.VisitMedia) error
	Get(ctx context.Context, visitID, mediaID uuid.UUID) (*domain.VisitMedia, error)
	ListByVisit(ctx context.Context, visitID uuid.UUID) ([]*domain.VisitMedia, error)
	Delete(ctx context.Context, id uuid.UUID) error
	DeleteAllForVisit(ctx context.Context, visitID uuid.UUID) error
	Exists(ctx context.Context, visitID, mediaID uuid.UUID) (bool, error)
}

type VisitPlanRepository interface {
	Add(ctx context.Context, plan *domain.VisitPlan) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.VisitPlan, error)
	GetByEmployeeAndDate(ctx context.Context, employeeID uuid.UUID, planDate time.Time) (*domain.VisitPlan, error)
	ListByEmployee(ctx context.Context, employeeID uuid.UUID) ([]*domain.VisitPlan, error)
	FindNextPlanForRetailPoint(ctx context.Context, employeeID, retailPointID uuid.UUID, fromDate time.Time) (*domain.VisitPlan, error)
	DeleteAll(ctx context.Context, fromDate *time.Time) error
}

type VisitPlanItemRepository interface {
	AddMany(ctx context.Context, items []*domain.VisitPlanItem) error
	ListByPlan(ctx context.Context, visitPlanID uuid.UUID) ([]*domain.VisitPlanItem, error)
	DeleteByPlan(ctx context.Context, visitPlanID uuid.UUID) error
	CountByPlanID(ctx context.Context, planID uuid.UUID) (int, error)
}

type VisitScheduleRuleRepository interface {
	Add(ctx context.Context, rule *domain.VisitScheduleRule) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.VisitScheduleRule, error)
	Update(ctx context.Context, rule *domain.VisitScheduleRule) error
	Delete(ctx context.Context, id uuid.UUID) error
	ListByRetailPoint(ctx context.Context, retailPointID uuid.UUID) ([]*domain.VisitScheduleRule, error)
	ListByRetailPoints(ctx context.Context, retailPointIDs []uuid.UUID) ([]*domain.VisitScheduleRule, error)
	GetActiveRulesByWeekday(ctx context.Context, weekday domain.Weekday) ([]*domain.VisitScheduleRule, error)
	GetActiveRulesForDay(ctx context.Context, day time.Time) ([]*domain.VisitScheduleRule, error)
	ReplaceForRetailPoint(ctx context.Context, retailPointID uuid.UUID, rules []*domain.VisitScheduleRule) error
}

type NotificationRepository interface {
	Add(ctx context.Context, n *domain.Notification) error
	AddOnce(ctx context.Context, n *domain.Notification) (bool, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Notification, error)
	ListByEmployee(ctx context.Context, employeeID uuid.UUID, onlyUnread bool, limit, offset int) ([]*domain.Notification, error)
	CountUnreadByEmployee(ctx context.Context, employeeID uuid.UUID) (int, error)
	Update(ctx context.Context, n *domain.Notification) error
	MarkAllAsRead(ctx context.Context, employeeID uuid.UUID) error
	Delete(ctx context.Context, id uuid.UUID) error
}

type OutboxRepository interface {
	Add(ctx context.Context, msg *domain.OutboxMessage) error
	ListUnprocessed(ctx context.Context, limit int) ([]*domain.OutboxMessage, error)
	MarkProcessed(ctx context.Context, id uuid.UUID) error
}

type PaymentRepository interface {
	Add(ctx context.Context, tx *domain.PaymentTransaction) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.PaymentTransaction, error)
	GetByProviderExternalID(ctx context.Context, provider domain.PaymentProvider, externalID string) (*domain.PaymentTransaction, error)
	GetByProviderExternalIDForUpdate(ctx context.Context, provider domain.PaymentProvider, externalID string) (*domain.PaymentTransaction, error)
	HasActiveTransaction(ctx context.Context, orderID uuid.UUID, provider domain.PaymentProvider, minCreateTimeMs int64) (bool, error)
	ListPaymeByPeriod(ctx context.Context, fromMs, toMs int64) ([]*domain.PaymentTransaction, error)
	Update(ctx context.Context, tx *domain.PaymentTransaction) error
	UpdateFiscalData(ctx context.Context, id uuid.UUID, fiscalData map[string]any) error
	GetPaymeKey(ctx context.Context) (*domain.PaymeKey, error)
	UpsertPaymeKey(ctx context.Context, key *domain.PaymeKey) error
}
