package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	"warkoporder/internal/audit"
	"warkoporder/internal/auth"
	"warkoporder/internal/cashier"
	"warkoporder/internal/config"
	"warkoporder/internal/developer"
	"warkoporder/internal/inventory"
	"warkoporder/internal/kitchen"
	"warkoporder/internal/menu"
	"warkoporder/internal/ordering"
	"warkoporder/internal/payment"
	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
	"warkoporder/internal/platform/realtime"
	"warkoporder/internal/reporting"
	"warkoporder/internal/store"
	"warkoporder/internal/table"
)

func main() {
	cfg := config.Load()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		slog.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	txm := database.NewTxManager(pool)
	auditRec := audit.NewRecorder()
	broker := realtime.NewBroker()

	// Repositories
	storeRepo := store.NewRepository()
	authRepo := auth.NewRepository()
	menuRepo := menu.NewRepository()
	tableRepo := table.NewRepository()

	// Services
	storeSvc := store.NewService(txm, storeRepo, auditRec)
	authSvc := auth.NewService(txm, authRepo, auditRec, cfg.SessionTTL)
	menuSvc := menu.NewService(txm, menuRepo)
	tableSvc := table.NewService(txm, tableRepo, storeSvc)
	tableMgmtSvc := table.NewManagementService(tableSvc, auditRec, broker)
	orderSvc := ordering.NewService(txm, menuRepo, tableRepo, storeRepo, auditRec)
	orderSvc.AttachBroker(broker)
	kitchenSvc := kitchen.NewService(txm, auditRec, broker)
	duitkuClient := payment.NewDuitkuClient(cfg)
	paymentSvc := payment.NewService(txm, storeRepo, auditRec, broker, duitkuClient)
	inventorySvc := inventory.NewService(txm, storeRepo, auditRec)
	cashierSvc := cashier.NewService(txm, auditRec)
	reportingSvc := reporting.NewService(txm, storeSvc, auditRec)
	devSvc := developer.NewService(txm, auditRec)

	// Handlers
	storeHandler := store.NewHandler(storeSvc)
	authHandler := auth.NewHandler(authSvc, cfg.CookieSecure)
	menuHandler := menu.NewHandler(menuSvc)
	tableHandler := table.NewHandler(tableSvc)
	tableMgmtHandler := table.NewManagementHandler(tableMgmtSvc)
	orderHandler := ordering.NewHandler(orderSvc)
	kitchenHandler := kitchen.NewHandler(kitchenSvc)
	paymentHandler := payment.NewHandler(paymentSvc)
	inventoryHandler := inventory.NewHandler(inventorySvc)
	cashierHandler := cashier.NewHandler(cashierSvc)
	reportingHandler := reporting.NewHandler(reportingSvc, storeSvc)
	devHandler := developer.NewHandler(devSvc)

	// Rate limiters
	publicLimiter := httpserver.NewRateLimiter(cfg.PublicRateLimitPerMin)
	loginLimiter := httpserver.NewRateLimiter(cfg.LoginRateLimitPerMin)

	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(httpserver.SecurityHeadersMiddleware)
	r.Use(httpserver.MaxBodyBytesMiddleware(1 << 20)) // 1 MB max request body
	r.Use(httpserver.CorrelationMiddleware)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSAllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "Idempotency-Key", "X-Correlation-ID"},
		ExposedHeaders:   []string{"X-Correlation-ID"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// Health & Readiness probes
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		httpserver.WriteJSON(w, r, http.StatusOK, map[string]string{
			"status": "ok",
			"env":    cfg.AppEnv,
		})
	})
	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, pingCancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer pingCancel()
		if err := pool.Ping(pingCtx); err != nil {
			httpserver.WriteError(w, r, http.StatusServiceUnavailable, "DB_UNAVAILABLE", "Database belum siap.", nil)
			return
		}
		httpserver.WriteJSON(w, r, http.StatusOK, map[string]string{
			"status":   "ready",
			"database": "connected",
		})
	})

	r.Route("/api/v1", func(r chi.Router) {
		// Public Customer QR & Ordering routes (rate limited)
		r.Group(func(r chi.Router) {
			r.Use(publicLimiter.Middleware)
			r.Get("/public/store", storeHandler.GetPublicSettings)
			r.Get("/public/menu", menuHandler.GetPublicMenu)
			r.Get("/public/qr/{token}", tableHandler.ResolveQR)
			r.Post("/public/orders", orderHandler.CreateCustomerOrder)
			r.Get("/public/orders/track/{orderToken}", orderHandler.TrackOrder)
			r.Get("/public/orders/track/{orderToken}/payments", paymentHandler.GetPublicOrderPayments)
			r.Post("/public/orders/track/{orderToken}/qris", paymentHandler.CreatePublicQRIS)
		})

		// Duitku Webhook callback endpoint (verified via MD5 signature + idempotent)
		r.Post("/webhooks/duitku", paymentHandler.DuitkuWebhook)

		// Auth routes
		r.With(loginLimiter.Middleware).Post("/auth/login", authHandler.Login)
		r.With(authHandler.RequireAuth).Get("/auth/me", authHandler.Me)
		r.With(authHandler.RequireAuth).Post("/auth/logout", authHandler.Logout)

		// Protected Staff routes
		r.Group(func(r chi.Router) {
			r.Use(authHandler.RequireAuth)

			// Realtime SSE event stream
			r.Get("/events/stream", broker.ServeSSE)

			// Tables & Table Management (Cashier & Owner)
			r.With(authHandler.RequireRole("CASHIER", "OWNER")).
				Get("/tables", tableHandler.ListTables)
			r.With(authHandler.RequirePermission("table.close_session")).
				Patch("/tables/{tableID}/status", tableMgmtHandler.UpdateStatus)
			r.With(authHandler.RequirePermission("table.close_session")).
				Post("/tables/{tableID}/close-session", tableMgmtHandler.CloseSession)
			r.With(authHandler.RequirePermission("table.close_session")).
				Post("/tables/{tableID}/move-session", tableMgmtHandler.MoveSession)

			// Orders & Cashier POS (Cashier & Owner)
			r.With(authHandler.RequireRole("CASHIER", "OWNER")).
				Get("/orders", orderHandler.ListStaffOrders)
			r.With(authHandler.RequirePermission("order.create")).
				Post("/orders/walk-in", orderHandler.CreateWalkInOrder)
			r.With(authHandler.RequirePermission("payment.confirm_cash")).
				Post("/orders/{orderID}/confirm-cash", orderHandler.ConfirmCashPayment)
			r.With(authHandler.RequirePermission("order.cancel")).
				Post("/orders/{orderID}/cancel", orderHandler.CancelOrder)

			// Kitchen Display System (KDS: Kitchen & Owner; item status checks role per transition)
			r.With(authHandler.RequireRole("KITCHEN", "OWNER")).
				Get("/kitchen/queue", kitchenHandler.GetQueue)
			r.With(authHandler.RequirePermission("order.item.update_status")).
				Patch("/kitchen/items/{itemID}/status", kitchenHandler.UpdateItemStatus)

			// Payment Integrity, Duitku QRIS, Review & Refunds (Cashier & Owner)
			r.With(authHandler.RequireRole("CASHIER", "OWNER")).
				Get("/orders/{orderID}/payments", paymentHandler.GetOrderPayments)
			r.With(authHandler.RequirePermission("payment.confirm_cash")).
				Post("/orders/{orderID}/qris", paymentHandler.CreateStaffQRIS)
			r.With(authHandler.RequireRole("CASHIER", "OWNER")).
				Post("/payments/attempts/{attemptID}/reconcile", paymentHandler.ReconcileAttempt)
			r.With(authHandler.RequireRole("CASHIER", "OWNER")).
				Post("/payments/attempts/{attemptID}/simulate", paymentHandler.SimulateSandbox)
			r.With(authHandler.RequireRole("CASHIER", "OWNER")).
				Get("/payments/review", paymentHandler.ListReviewQueue)
			r.With(authHandler.RequirePermission("payment.confirm_cash")).
				Post("/payments/review/{attemptID}/resolve", paymentHandler.ResolveReview)
			r.With(authHandler.RequireRole("CASHIER", "OWNER")).
				Get("/refunds", paymentHandler.ListRefunds)
			r.With(authHandler.RequirePermission("payment.confirm_cash")).
				Post("/orders/{orderID}/refunds", paymentHandler.RequestRefund)
			r.With(authHandler.RequirePermission("payment.refund")).
				Post("/refunds/{refundID}/approve", paymentHandler.ApproveRefund)

			// Inventory, Stock Logs & Stock Opname (Kitchen & Owner)
			r.With(authHandler.RequireRole("KITCHEN", "OWNER")).
				Get("/inventory/ingredients", inventoryHandler.ListIngredients)
			r.With(authHandler.RequireRole("KITCHEN", "OWNER")).
				Get("/inventory/units", inventoryHandler.ListUnits)
			r.With(authHandler.RequireRole("KITCHEN", "OWNER")).
				Get("/inventory/logs", inventoryHandler.ListStockLogs)
			r.With(authHandler.RequirePermission("inventory.adjust")).
				Post("/inventory/movements", inventoryHandler.RecordMovement)
			r.With(authHandler.RequireRole("KITCHEN", "OWNER")).
				Get("/inventory/opnames", inventoryHandler.ListOpnames)
			r.With(authHandler.RequirePermission("inventory.adjust")).
				Post("/inventory/opnames", inventoryHandler.CreateOpname)
			r.With(authHandler.RequirePermission("inventory.approve_opname")).
				Post("/inventory/opnames/{opnameID}/approve", inventoryHandler.ApproveOpname)

			// Cashier Shift, Cash Movements & Expenses (Cashier & Owner)
			r.With(authHandler.RequireRole("CASHIER", "OWNER")).
				Get("/cashier/shifts", cashierHandler.GetOverview)
			r.With(authHandler.RequirePermission("cashier.open_shift")).
				Post("/cashier/shifts/open", cashierHandler.OpenShift)
			r.With(authHandler.RequirePermission("cashier.open_shift")).
				Post("/cashier/shifts/movements", cashierHandler.RecordCashMovement)
			r.With(authHandler.RequirePermission("cashier.close_shift")).
				Post("/cashier/shifts/close", cashierHandler.CloseShift)
			r.With(authHandler.RequireRole("CASHIER", "OWNER")).
				Get("/cashier/expenses", cashierHandler.ListExpenses)
			r.With(authHandler.RequirePermission("expense.create")).
				Post("/cashier/expenses", cashierHandler.RecordExpense)

			// Owner Dashboard, Reports, Menu Pricing & Dynamic Store Settings (Owner & Developer)
			r.With(authHandler.RequirePermission("report.view_financial")).
				Get("/admin/dashboard", reportingHandler.GetDashboard)
			r.With(authHandler.RequirePermission("settings.manage")).
				Put("/admin/settings", reportingHandler.UpdateSettings)
			r.With(authHandler.RequirePermission("menu.update_price")).
				Patch("/admin/menus/{menuID}", reportingHandler.UpdateMenu)

			// Developer Superadmin Console (EXCLUSIVE to DEVELOPER via dev.manage)
			r.Route("/dev", func(r chi.Router) {
				r.Use(authHandler.RequirePermission("dev.manage"))
				r.Get("/staff", devHandler.ListStaff)
				r.Post("/staff", devHandler.CreateStaff)
				r.Patch("/staff/{userID}", devHandler.UpdateStaff)
				r.Post("/categories", devHandler.CreateCategory)
				r.Post("/menus", devHandler.CreateMenu)
				r.Delete("/menus/{menuID}", devHandler.DeactivateMenu)
				r.Post("/tables", devHandler.CreateTable)
				r.Post("/tables/{tableID}/rotate-qr", devHandler.RotateTableQR)
				r.Post("/ingredients", devHandler.CreateIngredient)
			})
		})
	})

	srv := &http.Server{
		Addr:              ":" + cfg.HTTPPort,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		// WriteTimeout kept 0 so long-lived SSE streams (/api/v1/events/stream) are not severed
		IdleTimeout: 60 * time.Second,
	}

	// Start background QRIS expiry worker
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	go paymentSvc.StartExpiryWorker(workerCtx)

	go func() {
		slog.Info("WarkopOrder API listening",
			"port", cfg.HTTPPort,
			"env", cfg.AppEnv,
			"duitku_env", cfg.DuitkuEnv,
			"duitku_mock", cfg.DuitkuMockMode,
			"duitku_merchant", cfg.DuitkuMerchantCode,
			"duitku_method", cfg.DuitkuPaymentMethod,
			"duitku_callback", cfg.DuitkuCallbackURL,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down WarkopOrder API...")
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	_ = srv.Shutdown(shutCtx)
}
