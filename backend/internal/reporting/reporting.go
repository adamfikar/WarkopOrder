package reporting

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/audit"
	"warkoporder/internal/auth"
	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
	"warkoporder/internal/store"
)

type SalesSummary struct {
	TotalOrders     int     `json:"total_orders"`
	PaidOrders      int     `json:"paid_orders"`
	CancelledOrders int     `json:"cancelled_orders"`
	GrossSales      float64 `json:"gross_sales"`
	TotalItemsSold  int     `json:"total_items_sold"`
	AvgOrderValue   float64 `json:"avg_order_value"`
}

type PaymentMethodSummary struct {
	CashTotal    float64 `json:"cash_total"`
	QRISTotal    float64 `json:"qris_total"`
	RefundsTotal float64 `json:"refunds_total"`
	ReviewCount  int     `json:"review_count"`
}

type TopMenuRow struct {
	MenuName string  `json:"menu_name"`
	QtySold  int     `json:"qty_sold"`
	Revenue  float64 `json:"revenue"`
}

type AuditRow struct {
	ID         uuid.UUID `json:"id"`
	ActorType  string    `json:"actor_type"`
	Action     string    `json:"action"`
	EntityType string    `json:"entity_type"`
	Reason     string    `json:"reason"`
	Source     string    `json:"source"`
	CreatedAt  time.Time `json:"created_at"`
}

type OwnerDashboardResponse struct {
	PeriodDays      int                  `json:"period_days"`
	Sales           SalesSummary         `json:"sales"`
	Payments        PaymentMethodSummary `json:"payments"`
	TopMenus        []TopMenuRow         `json:"top_menus"`
	LowStockCount   int                  `json:"low_stock_count"`
	ExpensesTotal   float64              `json:"expenses_total"`
	PendingOpnames  int                  `json:"pending_opnames"`
	RecentAuditLogs []AuditRow           `json:"recent_audit_logs"`
}

type UpdateMenuOwnerRequest struct {
	BasePrice       float64 `json:"base_price" validate:"gte=0"`
	IsAvailable     bool    `json:"is_available"`
	PrepTimeMinutes int     `json:"prep_time_minutes" validate:"gte=0,lte=120"`
	PriceReason     string  `json:"price_reason" validate:"max=200"`
}

type Service struct {
	txm      *database.TxManager
	storeSvc *store.Service
	auditRec *audit.Recorder
}

func NewService(txm *database.TxManager, storeSvc *store.Service, auditRec *audit.Recorder) *Service {
	return &Service{txm: txm, storeSvc: storeSvc, auditRec: auditRec}
}

func (s *Service) GetDashboard(ctx context.Context, days int) (OwnerDashboardResponse, error) {
	if days <= 0 || days > 90 {
		days = 7
	}
	pool := s.txm.Pool()
	resp := OwnerDashboardResponse{
		PeriodDays:      days,
		TopMenus:        make([]TopMenuRow, 0),
		RecentAuditLogs: make([]AuditRow, 0),
	}

	_ = pool.QueryRow(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE payment_status = 'PAID'),
			COUNT(*) FILTER (WHERE status = 'CANCELLED'),
			COALESCE(SUM(total_amount) FILTER (WHERE payment_status = 'PAID' AND status != 'CANCELLED'), 0)::float8
		FROM orders
		WHERE created_at >= NOW() - ($1 || ' days')::interval
	`, strconv.Itoa(days)).Scan(&resp.Sales.TotalOrders, &resp.Sales.PaidOrders, &resp.Sales.CancelledOrders, &resp.Sales.GrossSales)

	_ = pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(oi.quantity), 0)
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		WHERE o.payment_status = 'PAID' AND oi.status != 'CANCELLED'
		  AND o.created_at >= NOW() - ($1 || ' days')::interval
	`, strconv.Itoa(days)).Scan(&resp.Sales.TotalItemsSold)

	if resp.Sales.PaidOrders > 0 {
		resp.Sales.AvgOrderValue = resp.Sales.GrossSales / float64(resp.Sales.PaidOrders)
	}

	_ = pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(amount) FILTER (WHERE method = 'CASH' AND status = 'SUCCESS'), 0)::float8,
			COALESCE(SUM(amount) FILTER (WHERE method = 'QRIS' AND status = 'SUCCESS'), 0)::float8
		FROM payments
		WHERE created_at >= NOW() - ($1 || ' days')::interval
	`, strconv.Itoa(days)).Scan(&resp.Payments.CashTotal, &resp.Payments.QRISTotal)

	_ = pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount), 0)::float8
		FROM refunds
		WHERE status = 'COMPLETED' AND created_at >= NOW() - ($1 || ' days')::interval
	`, strconv.Itoa(days)).Scan(&resp.Payments.RefundsTotal)

	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM payment_attempts WHERE status = 'REVIEW_REQUIRED'`).Scan(&resp.Payments.ReviewCount)

	tmRows, err := pool.Query(ctx, `
		SELECT oi.menu_name_snapshot, SUM(oi.quantity)::int, SUM(oi.final_amount)::float8
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		WHERE o.payment_status = 'PAID' AND oi.status != 'CANCELLED'
		  AND o.created_at >= NOW() - ($1 || ' days')::interval
		GROUP BY oi.menu_name_snapshot
		ORDER BY SUM(oi.quantity) DESC
		LIMIT 10
	`, strconv.Itoa(days))
	if err == nil {
		for tmRows.Next() {
			var r TopMenuRow
			if err := tmRows.Scan(&r.MenuName, &r.QtySold, &r.Revenue); err == nil {
				resp.TopMenus = append(resp.TopMenus, r)
			}
		}
		tmRows.Close()
	}

	_ = pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM ingredients WHERE is_active = TRUE AND (on_hand_qty - reserved_qty) <= min_stock_qty
	`).Scan(&resp.LowStockCount)

	_ = pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount), 0)::float8 FROM expenses WHERE created_at >= NOW() - ($1 || ' days')::interval
	`, strconv.Itoa(days)).Scan(&resp.ExpensesTotal)

	_ = pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_opnames WHERE status = 'PENDING_APPROVAL'`).Scan(&resp.PendingOpnames)

	aRows, err := pool.Query(ctx, `
		SELECT id, actor_type, action, entity_type, reason, source, created_at
		FROM audit_logs
		ORDER BY created_at DESC
		LIMIT 30
	`)
	if err == nil {
		for aRows.Next() {
			var a AuditRow
			if err := aRows.Scan(&a.ID, &a.ActorType, &a.Action, &a.EntityType, &a.Reason, &a.Source, &a.CreatedAt); err == nil {
				resp.RecentAuditLogs = append(resp.RecentAuditLogs, a)
			}
		}
		aRows.Close()
	}

	return resp, nil
}

func (s *Service) UpdateMenuOwner(ctx context.Context, menuID uuid.UUID, req UpdateMenuOwnerRequest, actor auth.Principal, corrID string) error {
	return s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var oldPrice float64
		var oldAvail bool
		if err := tx.QueryRow(ctx, `SELECT base_price::float8, is_available FROM menus WHERE id = $1 FOR UPDATE`, menuID).Scan(&oldPrice, &oldAvail); err != nil {
			return httpserver.NewAppError(http.StatusNotFound, "MENU_NOT_FOUND", "Menu tidak ditemukan.")
		}

		if _, err := tx.Exec(ctx, `
			UPDATE menus
			SET base_price = $1, is_available = $2, prep_time_minutes = $3, updated_by = $4, updated_at = NOW()
			WHERE id = $5
		`, req.BasePrice, req.IsAvailable, req.PrepTimeMinutes, actor.UserID, menuID); err != nil {
			return err
		}

		if oldPrice != req.BasePrice {
			if _, err := tx.Exec(ctx, `
				INSERT INTO menu_price_history (menu_id, old_price, new_price, reason, changed_by)
				VALUES ($1, $2, $3, $4, $5)
			`, menuID, oldPrice, req.BasePrice, strings.TrimSpace(req.PriceReason), actor.UserID); err != nil {
				return err
			}
		}

		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "menu.update",
			EntityType:    "menu",
			EntityID:      menuID.String(),
			Reason:        strings.TrimSpace(req.PriceReason),
			Source:        "ADMIN_UI",
			OldValue:      map[string]any{"base_price": oldPrice, "is_available": oldAvail},
			NewValue:      map[string]any{"base_price": req.BasePrice, "is_available": req.IsAvailable},
			CorrelationID: corrID,
		})
	})
}

type Handler struct {
	svc      *Service
	storeSvc *store.Service
}

func NewHandler(svc *Service, storeSvc *store.Service) *Handler {
	return &Handler{svc: svc, storeSvc: storeSvc}
}

func (h *Handler) GetDashboard(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if days <= 0 {
		days = 7
	}
	resp, err := h.svc.GetDashboard(r.Context(), days)
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, resp)
}

func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req store.UpdateSettingsRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	updated, err := h.storeSvc.UpdateSettings(r.Context(), req, actor.UserID, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, updated)
}

func (h *Handler) UpdateMenu(w http.ResponseWriter, r *http.Request) {
	menuID, err := uuid.Parse(chi.URLParam(r, "menuID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_MENU_ID", "ID menu tidak valid.", nil)
		return
	}
	var req UpdateMenuOwnerRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	if err := h.svc.UpdateMenuOwner(r.Context(), menuID, req, actor, httpserver.CorrelationID(r.Context())); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]bool{"updated": true})
}
