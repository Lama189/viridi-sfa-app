package http

import (
	"log/slog"
	"net/http"

	"github.com/Lama189/viridi-sfa-app/backend/internal/config"
	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/redis"
	"github.com/Lama189/viridi-sfa-app/backend/internal/infrastructure/security"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/analytics"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/auth"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/catalog"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/orders"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/payments"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/retail"
	"github.com/Lama189/viridi-sfa-app/backend/internal/service/visits"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type RouterDeps struct {
	Config       *config.Config
	Logger       *slog.Logger
	Security     *security.Utils
	RateLimiter  *redis.RateLimiter
	AuthSvc      *auth.Service
	CatalogSvc   *catalog.Service
	RetailSvc    *retail.Service
	OrdersSvc    *orders.Service
	PaymentsSvc  *payments.Service
	VisitsSvc    *visits.Service
	AnalyticsSvc *analytics.Service
}

func NewRouter(d RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.Recoverer)
	r.Use(RequestIDMiddleware)
	r.Use(CORSMiddleware(d.Config.HTTP.CORSOrigins))
	r.Use(SecurityHeadersMiddleware)
	r.Use(LoggingAndMetricsMiddleware(d.Logger))
	r.Use(RateLimitMiddleware(d.RateLimiter, 100, 60, []RateRule{
		{Prefix: "/api/v1/employees/login", Limit: 5, Window: 60},
		{Prefix: "/api/v1/visit-plans/generate-routes", Limit: 2, Window: 60},
		{Prefix: "/api/v1/b2c", Limit: 1500, Window: 60},
	}))

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"message": "Welcome to Viridi SFA API!",
		})
	})
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "healthy"})
	})
	r.Handle("/metrics", promhttp.Handler())

	authH := NewAuthHandlers(d.AuthSvc)
	catH := NewCatalogHandlers(d.CatalogSvc)
	retH := NewRetailHandlers(d.RetailSvc)
	ordH := NewOrderHandlers(d.OrdersSvc)
	payH := NewPaymentHandlers(d.PaymentsSvc)
	visH := NewVisitHandlers(d.VisitsSvc, d.AnalyticsSvc)

	empAuth := AuthEmployeeMiddleware(d.Security, d.AuthSvc)
	cliAuth := AuthClientMiddleware(d.Security, d.AuthSvc)
	anyAuth := AuthAnyUserMiddleware(d.Security, d.AuthSvc)
	b2cAuth := AuthB2CAPIKeyMiddleware(d.Config.B2C.ServiceAPIKey)
	adminOnly := RequireRoles(domain.EmployeeRoleAdmin)
	warehouseStaff := RequireRoles(domain.EmployeeRoleAdmin, domain.EmployeeRoleWarehouseWorker)

	// Employees
	r.Route("/api/v1/employees", func(r chi.Router) {
		r.With(empAuth, adminOnly).Post("/register", authH.RegisterEmployee)
		r.Post("/login", authH.LoginEmployee)
		r.Post("/refresh", authH.RefreshEmployee)
		r.Group(func(r chi.Router) {
			r.Use(empAuth)
			r.Get("/me", authH.MeEmployee)
			r.Post("/fcm-token", authH.RegisterDevice)
			r.Delete("/fcm-token", authH.RemoveDevice)
			r.Get("/devices", authH.ListMyDevices)
			r.With(adminOnly).Get("/", authH.ListEmployees)
			r.With(adminOnly).Get("/{employee_id}", authH.GetEmployee)
			r.With(adminOnly).Patch("/{employee_id}", authH.UpdateEmployee)
			r.With(adminOnly).Delete("/{employee_id}", authH.DeleteEmployee)
		})
	})

	// Clients
	r.Route("/api/v1/clients", func(r chi.Router) {
		r.Post("/register", authH.RegisterClient)
		r.Post("/login", authH.LoginClient)
		r.Post("/telegram-login", authH.LoginClientTelegram)
		r.Post("/join-by-invite", authH.JoinByInvite)
		r.Get("/by-telegram/{telegram_chat_id}", authH.GetClientByTelegramChatID)
		r.Post("/refresh", authH.RefreshClient)
		r.Group(func(r chi.Router) {
			r.Use(cliAuth)
			r.Get("/me", authH.MeClient)
		})
		r.Group(func(r chi.Router) {
			r.Use(anyAuth)
			r.Post("/{client_id}/leave-retail-point", retH.LeaveRetailPointByClient)
			r.Get("/{client_id}/orders", ordH.ListOrdersByClientID)
			r.Get("/{client_id}/retail-point/orders", ordH.ListOrdersByClientRetailPoint)
		})
		r.Group(func(r chi.Router) {
			r.Use(empAuth)
			r.Get("/", authH.ListClients)
			r.Get("/{client_id}", authH.GetClient)
			r.Patch("/{client_id}", authH.UpdateClient)
			r.Delete("/{client_id}", authH.DeleteClient)
		})
	})

	// Categories
	r.Route("/api/v1/categories", func(r chi.Router) {
		r.Get("/", catH.ListCategories)
		r.Get("/{category_id}", catH.GetCategory)
		r.Group(func(r chi.Router) {
			r.Use(empAuth, adminOnly)
			r.Post("/", catH.CreateCategory)
			r.Patch("/{category_id}", catH.UpdateCategory)
			r.Delete("/{category_id}", catH.DeleteCategory)
		})
	})

	// Warehouses
	r.Route("/api/v1/warehouses", func(r chi.Router) {
		r.Use(empAuth)
		r.Get("/", catH.ListWarehouses)
		r.Get("/{warehouse_id}", catH.GetWarehouse)
		r.With(adminOnly).Post("/", catH.CreateWarehouse)
		r.With(adminOnly).Patch("/{warehouse_id}", catH.UpdateWarehouse)
	})

	// Products
	r.Route("/api/v1/products", func(r chi.Router) {
		r.Get("/", catH.ListProducts)
		r.Get("/{product_id}", catH.GetProduct)
		r.Group(func(r chi.Router) {
			r.Use(empAuth, adminOnly)
			r.Post("/", catH.CreateProduct)
			r.Patch("/{product_id}", catH.UpdateProduct)
			r.Delete("/{product_id}", catH.DeleteProduct)
		})
	})

	// Stocks
	r.Route("/api/v1/stocks", func(r chi.Router) {
		r.Use(empAuth)
		r.With(adminOnly).Post("/", catH.CreateStock)
		r.With(warehouseStaff).Post("/replenish", catH.IncreaseStock)
		r.Post("/adjust", catH.AdjustStock)
		r.With(warehouseStaff).Post("/write-off", catH.WriteOffStock)
		r.Get("/", catH.GetStocksByWarehouse)
		r.Get("/transactions", catH.ListStockTransactions)
	})

	// Media
	r.Route("/api/v1/media", func(r chi.Router) {
		r.Get("/{media_id}/content", catH.GetMediaContent)
		r.Get("/{media_id}/thumbnail", catH.GetMediaThumbnail)
		r.With(empAuth).Post("/upload", catH.UploadMedia)
	})

	// Retail Points
	r.Route("/api/v1/retail_points", func(r chi.Router) {
		r.Use(empAuth)
		r.Get("/by-weekday/{weekday}", retH.ListRetailPointsByWeekday)
		r.Post("/", retH.CreateRetailPoint)
		r.With(adminOnly).Post("/bulk", retH.BulkCreateRetailPoints)
		r.Get("/", retH.ListRetailPoints)
		r.Get("/my", retH.ListMyRetailPoints)
		r.Get("/debtors", retH.ListDebtors)
		r.Get("/{retail_point_id}", retH.GetRetailPoint)
		r.Get("/{retail_point_id}/details", retH.GetRetailPointDetails)
		r.Patch("/{retail_point_id}", retH.UpdateRetailPoint)
		r.With(adminOnly).Delete("/{retail_point_id}", retH.DeleteRetailPoint)
		r.Post("/{retail_point_id}/assign-agent", retH.AssignEmployee)
		r.Get("/{retail_point_id}/code", retH.GetInviteCode)
		r.Post("/{retail_point_id}/code/regenerate", retH.RegenerateInviteCode)
		r.Get("/{retail_point_id}/members", retH.ListMembers)
		r.Get("/{retail_point_id}/debts", visH.ListRetailPointDebts)
		r.Get("/{retail_point_id}/orders", ordH.ListOrdersByRetailPoint)
		r.Delete("/members/{member_id}", retH.RemoveMember)
	})

	// Orders
	r.Route("/api/v1/orders", func(r chi.Router) {
		r.With(cliAuth).Post("/client", ordH.CreateOrderByClient)
		r.With(cliAuth).Get("/client/my", ordH.ListMyClientOrders)
		r.With(cliAuth).Delete("/{order_id}", ordH.CancelOrderByClient)
		r.With(anyAuth).Get("/{order_id}", ordH.GetOrder)
		r.Group(func(r chi.Router) {
			r.Use(empAuth)
			r.Post("/", ordH.CreateOrderByEmployee)
			r.Get("/", ordH.ListOrders)
			r.Get("/counters", ordH.GetOrdersCounters)
			r.Post("/load-today", ordH.LoadTodayOrders)
			r.Post("/{order_id}/confirm", ordH.Transition("confirm"))
			r.Post("/{order_id}/start-assembly", ordH.Transition("start_assembly"))
			r.Post("/{order_id}/assemble", ordH.Transition("complete_assembly"))
			r.Post("/{order_id}/load", ordH.Transition("load"))
			r.Post("/{order_id}/ship", ordH.Transition("ship"))
			r.Post("/{order_id}/deliver", ordH.Transition("deliver"))
			r.Post("/{order_id}/cancel", ordH.Transition("cancel"))
			r.Post("/{order_id}/mark-paid", ordH.MarkOrderPaid)
		})
	})

	// B2C Integration
	r.Route("/api/v1/b2c", func(r chi.Router) {
		r.Use(b2cAuth)
		r.Post("/stocks/check", ordH.B2CCheckStocks)
		r.Post("/stocks/reserve", ordH.B2CReserveStocks)
		r.Post("/stocks/commit", ordH.B2CCommitStocks)
		r.Post("/stocks/release", ordH.B2CReleaseStocks)
		r.Get("/retail-points", retH.B2CListRetailPoints)
	})

	// Visits
	r.Route("/api/v1/visits", func(r chi.Router) {
		r.Use(empAuth)
		r.Post("/start", visH.StartVisit)
		r.Post("/{visit_id}/finish", visH.FinishVisit)
		r.Post("/{visit_id}/cancel", visH.CancelVisit)
		r.Get("/", visH.ListVisits)
		r.Get("/{visit_id}", visH.GetVisitDetails)
		r.Get("/{visit_id}/details", visH.GetVisitDetails)
		r.Post("/{visit_id}/debts", visH.AddDebt)
		r.Patch("/debts/{debt_id}", visH.UpdateDebt)
		r.Delete("/debts/{debt_id}", visH.DeleteDebt)
		r.Post("/{visit_id}/media", visH.AttachMedia)
		r.Get("/{visit_id}/media", visH.ListVisitMedia)
		r.Delete("/{visit_id}/media/{media_id}", visH.DetachMedia)
	})

	// Visit Plans
	r.Route("/api/v1/visit-plans", func(r chi.Router) {
		r.Use(empAuth)
		r.Get("/today", visH.GetTodayVisitPlan)
		r.Get("/my", visH.ListMyVisitPlans)
		r.Get("/{plan_date}", visH.GetVisitPlanByDate)
		r.With(adminOnly).Post("/generate", visH.GenerateVisitPlanForEmployee)
		r.With(adminOnly).Post("/generate-routes", visH.GenerateRoutes)
		r.With(adminOnly).Post("/clear-routes", visH.ClearRoutes)
	})

	// Notifications
	r.Route("/api/v1/notifications", func(r chi.Router) {
		r.Use(empAuth)
		r.Get("/", visH.ListNotifications)
		r.Get("/unread-count", visH.UnreadCount)
		r.Post("/{notification_id}/read", visH.MarkNotificationRead)
		r.Post("/read-all", visH.MarkAllNotificationsRead)
		r.Delete("/{notification_id}", visH.DeleteNotification)
	})

	// Dashboard
	r.Route("/api/v1/dashboard", func(r chi.Router) {
		r.Use(empAuth)
		r.Get("/", visH.EmployeeDashboard)
		r.Get("/daily-report", visH.DailyReport)
	})

	// Payments (Payme Merchant API, Click Shop API, Checkout)
	r.Route("/api/v1/payments", func(r chi.Router) {
		r.HandleFunc("/payme", payH.PaymeRPC)
		r.Post("/click/prepare", payH.ClickPrepare)
		r.Post("/click/complete", payH.ClickComplete)
		r.With(cliAuth).Post("/checkout", payH.Checkout)
		r.With(empAuth).Post("/employee/checkout", payH.Checkout)
	})

	return r
}
