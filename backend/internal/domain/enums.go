package domain

type Weekday int

const (
	WeekdayMonday    Weekday = 0
	WeekdayTuesday   Weekday = 1
	WeekdayWednesday Weekday = 2
	WeekdayThursday  Weekday = 3
	WeekdayFriday    Weekday = 4
	WeekdaySaturday  Weekday = 5
	WeekdaySunday    Weekday = 6
)

func (w Weekday) IsValid() bool {
	return w >= WeekdayMonday && w <= WeekdaySunday
}

type EmployeeRole string

const (
	EmployeeRoleAdmin           EmployeeRole = "admin"
	EmployeeRoleAgent           EmployeeRole = "agent"
	EmployeeRoleWarehouseWorker EmployeeRole = "warehouse_worker"
)

func (r EmployeeRole) IsValid() bool {
	switch r {
	case EmployeeRoleAdmin, EmployeeRoleAgent, EmployeeRoleWarehouseWorker:
		return true
	default:
		return false
	}
}

type ClientType string

const (
	ClientTypeB ClientType = "B"
	ClientTypeC ClientType = "C"
)

func (t ClientType) IsValid() bool {
	return t == ClientTypeB || t == ClientTypeC
}

type OrderStatus string

const (
	OrderStatusPending         OrderStatus = "pending"
	OrderStatusConfirmed       OrderStatus = "confirmed"
	OrderStatusAssemblyStarted OrderStatus = "assembly_started"
	OrderStatusAssembled       OrderStatus = "assembled"
	OrderStatusLoaded          OrderStatus = "loaded"
	OrderStatusShipped         OrderStatus = "shipped"
	OrderStatusDelivered       OrderStatus = "delivered"
	OrderStatusCancelled       OrderStatus = "cancelled"
)

type StockTransactionType string

const (
	StockTxReceipt           StockTransactionType = "receipt"
	StockTxReservation       StockTransactionType = "reservation"
	StockTxCancelReservation StockTransactionType = "cancel_reservation"
	StockTxSale              StockTransactionType = "sale"
	StockTxWriteOff          StockTransactionType = "writeoff"
	StockTxReturn            StockTransactionType = "return"
	StockTxAdjustment        StockTransactionType = "adjustment"
)

type TransactionActorType string

const (
	ActorEmployee TransactionActorType = "employee"
	ActorClient   TransactionActorType = "client"
	ActorSystem   TransactionActorType = "system"
)

type StockReferenceType string

const (
	StockRefOrder     StockReferenceType = "order"
	StockRefReceipt   StockReferenceType = "receipt"
	StockRefTransfer  StockReferenceType = "transfer"
	StockRefInventory StockReferenceType = "inventory"
	StockRefReturn    StockReferenceType = "return"
	StockRefWriteOff  StockReferenceType = "writeoff"
)

type VisitStatus string

const (
	VisitStatusInProgress VisitStatus = "in_progress"
	VisitStatusCompleted  VisitStatus = "completed"
	VisitStatusCancelled  VisitStatus = "cancelled"
)

type VisitPlanStatus string

const (
	VisitPlanStatusPlanned   VisitPlanStatus = "planned"
	VisitPlanStatusCompleted VisitPlanStatus = "completed"
	VisitPlanStatusCancelled VisitPlanStatus = "cancelled"
)

type VisitPlanItemStatus string

const (
	VisitPlanItemPending   VisitPlanItemStatus = "pending"
	VisitPlanItemCompleted VisitPlanItemStatus = "completed"
	VisitPlanItemCancelled VisitPlanItemStatus = "cancelled"
)

type MediaBucket string

const (
	MediaBucketRetailPoints MediaBucket = "retail-point-images"
	MediaBucketProducts     MediaBucket = "product-images"
	MediaBucketVisits       MediaBucket = "visit-reports"
	MediaBucketDocuments    MediaBucket = "documents"
	MediaBucketAvatars      MediaBucket = "avatars"
)

type OrderEventType string

const (
	OrderEventCreated         OrderEventType = "order.created"
	OrderEventConfirmed       OrderEventType = "order.confirmed"
	OrderEventPlanned         OrderEventType = "order.planned"
	OrderEventAssemblyStarted OrderEventType = "order.assembly_started"
	OrderEventAssembled       OrderEventType = "order.assembled"
	OrderEventLoaded          OrderEventType = "order.loaded"
	OrderEventTakenByAgent    OrderEventType = "order.taken_by_agent"
	OrderEventDelivered       OrderEventType = "order.delivered"
	OrderEventCancelled       OrderEventType = "order.cancelled"
	OrderEventPaid            OrderEventType = "order.paid"
)

type PaymentMethod string

const (
	PaymentMethodCash     PaymentMethod = "cash"
	PaymentMethodPayme    PaymentMethod = "payme"
	PaymentMethodClick    PaymentMethod = "click"
	PaymentMethodTransfer PaymentMethod = "transfer"
)

func (m PaymentMethod) IsOnline() bool {
	return m == PaymentMethodPayme || m == PaymentMethodClick
}

type PaymentStatus string

const (
	PaymentStatusUnpaid   PaymentStatus = "unpaid"
	PaymentStatusPending  PaymentStatus = "pending"
	PaymentStatusPaid     PaymentStatus = "paid"
	PaymentStatusRefunded PaymentStatus = "refunded"
)

type PaymentProvider string

const (
	PaymentProviderPayme PaymentProvider = "payme"
	PaymentProviderClick PaymentProvider = "click"
)

type AggregateType string

const (
	AggregateOrder       AggregateType = "order"
	AggregateStock       AggregateType = "stock"
	AggregateClient      AggregateType = "client"
	AggregateRetailPoint AggregateType = "retail_point"
)

type RouteGenerationStart string

const (
	RouteStartToday    RouteGenerationStart = "today"
	RouteStartTomorrow RouteGenerationStart = "tomorrow"
	RouteStartNextWeek RouteGenerationStart = "next_week"
)
