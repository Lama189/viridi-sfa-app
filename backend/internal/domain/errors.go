package domain

import "errors"

var (
	// User / Auth
	ErrUserNotFound      = errors.New("user not found")
	ErrEmployeeNotFound  = errors.New("employee not found")
	ErrUserAlreadyExists = errors.New("user already exists")
	ErrInvalidPassword   = errors.New("invalid password")
	ErrUserNotActive     = errors.New("user is not active")
	ErrInvalidInviteCode = errors.New("invalid invite code")
	ErrClientHasOrders   = errors.New("client has orders and cannot be deleted")
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden")

	// Membership
	ErrMembershipNotFound      = errors.New("membership not found")
	ErrMembershipAlreadyExists = errors.New("membership already exists")

	// Media
	ErrMediaNotFound = errors.New("media not found")

	// Category
	ErrCategoryNotFound = errors.New("category not found")

	// Retail Point
	ErrRetailPointNotFound                = errors.New("retail point not found")
	ErrRetailPointAlreadyExists           = errors.New("retail point already exists")
	ErrRetailPointInactive                = errors.New("retail point is inactive")
	ErrRetailPointImageNotFound           = errors.New("retail point image not found")
	ErrRetailPointImageAlreadyExists      = errors.New("retail point image already exists")
	ErrRetailPointAssignmentAlreadyExists = errors.New("retail point assignment already exists")
	ErrRetailPointAssignmentNotFound      = errors.New("retail point assignment not found")
	ErrDuplicateRetailPoint               = errors.New("duplicate retail point")
	ErrBulkCreateRetailPointsRequestEmpty = errors.New("bulk create retail points request is empty")

	// Order
	ErrOrderNotFound      = errors.New("order not found")
	ErrInvalidOrderStatus = errors.New("invalid order status")
	ErrInvalidOrderState  = errors.New("invalid order state")

	// Warehouse & Product & Stock
	ErrWarehouseNotFound         = errors.New("warehouse not found")
	ErrWarehouseInactive         = errors.New("warehouse is inactive")
	ErrProductNotFound           = errors.New("product not found")
	ErrProductInactive           = errors.New("product is inactive")
	ErrStockNotFound             = errors.New("stock not found")
	ErrStockAlreadyExists        = errors.New("stock already exists")
	ErrInsufficientStock         = errors.New("insufficient stock")
	ErrInsufficientReservedStock = errors.New("insufficient reserved stock")
	ErrInsufficientReservation   = errors.New("insufficient reservation")
	ErrReservationNotFound       = errors.New("reservation not found")

	// Visit
	ErrVisitNotFound             = errors.New("visit not found")
	ErrVisitNotActive            = errors.New("visit is not active")
	ErrVisitDebtNotFound         = errors.New("visit debt not found")
	ErrVisitMediaNotFound        = errors.New("visit media not found")
	ErrVisitMediaAlreadyAttached = errors.New("visit media already attached")
	ErrEmployeeHasActiveVisit    = errors.New("employee already has an active visit")
	ErrVisitPlanNotFound         = errors.New("visit plan not found")
	ErrVisitPlanAlreadyExists    = errors.New("visit plan already exists")

	// Territory & Route Generator
	ErrInvalidEmployeesCount     = errors.New("invalid employees count")
	ErrNoActiveAgentsFound       = errors.New("no active agents found")
	ErrNoActiveRetailPoints      = errors.New("no active retail points")
	ErrTerritoryClustersNotBuilt = errors.New("territory clusters not built")

	// Notification
	ErrNotificationNotFound = errors.New("notification not found")

	// Validation
	ErrValidation = errors.New("validation error")
)

type InsufficientStockItem struct {
	SKU       string `json:"sku"`
	Requested int    `json:"requested"`
	Available int    `json:"available"`
}

type B2CInsufficientStockError struct {
	Message   string
	SKU       *string
	Requested *int
	Available *int
	Items     []InsufficientStockItem
}

func (e *B2CInsufficientStockError) Error() string {
	return e.Message
}

func (e *B2CInsufficientStockError) Unwrap() error {
	return ErrInsufficientStock
}
