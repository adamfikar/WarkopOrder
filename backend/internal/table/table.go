package table

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
	"warkoporder/internal/platform/security"
	"warkoporder/internal/store"
)

type Table struct {
	ID              uuid.UUID  `json:"id"`
	Code            string     `json:"code"`
	Name            string     `json:"name"`
	Capacity        int        `json:"capacity"`
	Status          string     `json:"status"`
	IsActive        bool       `json:"is_active"`
	ActiveSessionID *uuid.UUID `json:"active_session_id,omitempty"`
}

type QRContextResponse struct {
	Table       Table          `json:"table"`
	Store       store.Settings `json:"store"`
	HasOpen     bool           `json:"has_active_session"`
	IsStoreOpen bool           `json:"is_store_open"`
}

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

func (r *Repository) ResolveQRToken(ctx context.Context, db database.DBTX, tokenHash string) (Table, error) {
	var t Table
	err := db.QueryRow(ctx, `
		SELECT
			tb.id, tb.code, tb.name, tb.capacity, tb.status, tb.is_active,
			ts.id AS active_session_id
		FROM qr_tokens qt
		JOIN tables tb ON tb.id = qt.table_id
		LEFT JOIN table_sessions ts ON ts.table_id = tb.id AND ts.status = 'ACTIVE'
		WHERE qt.token_hash = $1
		  AND qt.is_active = TRUE
		  AND qt.revoked_at IS NULL
		  AND (qt.expires_at IS NULL OR qt.expires_at > NOW())
		  AND tb.is_active = TRUE
	`, tokenHash).Scan(&t.ID, &t.Code, &t.Name, &t.Capacity, &t.Status, &t.IsActive, &t.ActiveSessionID)
	return t, err
}

// GetOrCreateActiveSession locks the table row and ensures repeat orders reuse
// the existing ACTIVE session instead of creating duplicate sessions.
func (r *Repository) GetOrCreateActiveSession(ctx context.Context, tx pgx.Tx, tableID uuid.UUID, source string) (uuid.UUID, error) {
	var status string
	var isActive bool
	err := tx.QueryRow(ctx, `
		SELECT status, is_active FROM tables WHERE id = $1 FOR UPDATE
	`, tableID).Scan(&status, &isActive)
	if err != nil {
		return uuid.Nil, err
	}
	if !isActive || status == "MAINTENANCE" {
		return uuid.Nil, httpserver.NewAppError(http.StatusConflict, "TABLE_UNAVAILABLE", "Meja sedang tidak dapat digunakan. Silakan hubungi kasir.")
	}

	var sessionID uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT id FROM table_sessions
		WHERE table_id = $1 AND status = 'ACTIVE'
		FOR UPDATE
	`, tableID).Scan(&sessionID)
	if err == nil {
		// Repeat order on active session; ensure table status is OCCUPIED
		if status != "OCCUPIED" {
			_, _ = tx.Exec(ctx, `UPDATE tables SET status = 'OCCUPIED', updated_at = NOW() WHERE id = $1`, tableID)
		}
		return sessionID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO table_sessions (table_id, status, opened_by_source)
		VALUES ($1, 'ACTIVE', $2)
		RETURNING id
	`, tableID, source).Scan(&sessionID)
	if err != nil {
		return uuid.Nil, err
	}

	_, err = tx.Exec(ctx, `UPDATE tables SET status = 'OCCUPIED', updated_at = NOW() WHERE id = $1`, tableID)
	if err != nil {
		return uuid.Nil, err
	}

	return sessionID, nil
}

type TableOverview struct {
	Table
	SessionOpenedAt *time.Time `json:"session_opened_at,omitempty"`
	ActiveOrders    int        `json:"active_orders"`
}

func (r *Repository) ListOverview(ctx context.Context, db database.DBTX) ([]TableOverview, error) {
	rows, err := db.Query(ctx, `
		SELECT
			tb.id, tb.code, tb.name, tb.capacity, tb.status, tb.is_active,
			ts.id, ts.opened_at,
			COALESCE((
				SELECT COUNT(*)
				FROM orders o
				WHERE o.table_session_id = ts.id
				  AND o.status NOT IN ('SERVED', 'CANCELLED')
			), 0) AS active_orders
		FROM tables tb
		LEFT JOIN table_sessions ts ON ts.table_id = tb.id AND ts.status = 'ACTIVE'
		WHERE tb.is_active = TRUE
		ORDER BY tb.code
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make([]TableOverview, 0)
	for rows.Next() {
		var t TableOverview
		if err := rows.Scan(
			&t.ID, &t.Code, &t.Name, &t.Capacity, &t.Status, &t.IsActive,
			&t.ActiveSessionID, &t.SessionOpenedAt, &t.ActiveOrders,
		); err != nil {
			return nil, err
		}
		res = append(res, t)
	}
	return res, rows.Err()
}

type Service struct {
	txm      *database.TxManager
	repo     *Repository
	storeSvc *store.Service
}

func NewService(txm *database.TxManager, repo *Repository, storeSvc *store.Service) *Service {
	return &Service{txm: txm, repo: repo, storeSvc: storeSvc}
}

func (s *Service) ResolveQR(ctx context.Context, rawToken string) (QRContextResponse, error) {
	tokenHash := security.HashToken(rawToken)
	tb, err := s.repo.ResolveQRToken(ctx, s.txm.Pool(), tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return QRContextResponse{}, httpserver.NewAppError(http.StatusNotFound, "INVALID_QR_TOKEN", "QR meja tidak valid atau sudah dinonaktifkan. Silakan hubungi kasir.")
		}
		return QRContextResponse{}, err
	}
	if tb.Status == "MAINTENANCE" {
		return QRContextResponse{}, httpserver.NewAppError(http.StatusConflict, "TABLE_MAINTENANCE", "Meja ini sedang dalam perbaikan. Silakan pilih meja lain atau hubungi kasir.")
	}

	settings, err := s.storeSvc.GetSettings(ctx)
	if err != nil {
		return QRContextResponse{}, err
	}

	isStoreOpen := true
	if settings.RequireOpenShiftForQR {
		_ = s.txm.Pool().QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cashier_shifts WHERE status = 'OPEN')`).Scan(&isStoreOpen)
	}

	return QRContextResponse{
		Table:       tb,
		Store:       settings,
		HasOpen:     tb.ActiveSessionID != nil,
		IsStoreOpen: isStoreOpen,
	}, nil
}

func (s *Service) ListOverview(ctx context.Context) ([]TableOverview, error) {
	return s.repo.ListOverview(ctx, s.txm.Pool())
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ResolveQR(w http.ResponseWriter, r *http.Request) {
	rawToken := chi.URLParam(r, "token")
	resp, err := h.svc.ResolveQR(r.Context(), rawToken)
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, resp)
}

func (h *Handler) ListTables(w http.ResponseWriter, r *http.Request) {
	tables, err := h.svc.ListOverview(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, tables)
}
