package table

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/audit"
	"warkoporder/internal/auth"
	"warkoporder/internal/platform/httpserver"
	"warkoporder/internal/platform/realtime"
)

type UpdateStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=AVAILABLE NEEDS_CLEANING MAINTENANCE"`
	Reason string `json:"reason" validate:"max=200"`
}

type CloseSessionRequest struct {
	Force  bool   `json:"force"`
	Reason string `json:"reason" validate:"max=300"`
}

type MoveSessionRequest struct {
	TargetTableID uuid.UUID `json:"target_table_id" validate:"required"`
	Reason        string    `json:"reason" validate:"max=300"`
}

type ManagementService struct {
	svc      *Service
	auditRec *audit.Recorder
	broker   *realtime.Broker
}

func NewManagementService(svc *Service, auditRec *audit.Recorder, broker *realtime.Broker) *ManagementService {
	return &ManagementService{svc: svc, auditRec: auditRec, broker: broker}
}

func (m *ManagementService) UpdateStatus(ctx context.Context, tableID uuid.UUID, req UpdateStatusRequest, actor auth.Principal, corrID string) (Table, error) {
	var updated Table
	err := m.svc.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var oldStatus string
		err := tx.QueryRow(ctx, `SELECT status FROM tables WHERE id = $1 FOR UPDATE`, tableID).Scan(&oldStatus)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpserver.NewAppError(http.StatusNotFound, "TABLE_NOT_FOUND", "Meja tidak ditemukan.")
			}
			return err
		}

		var hasActive bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM table_sessions WHERE table_id = $1 AND status = 'ACTIVE')`, tableID).Scan(&hasActive)
		if err != nil {
			return err
		}
		if hasActive {
			return httpserver.NewAppError(http.StatusConflict, "TABLE_SESSION_ACTIVE", "Meja masih memiliki sesi aktif. Tutup atau pindahkan sesi terlebih dahulu.")
		}

		err = tx.QueryRow(ctx, `
			UPDATE tables
			SET status = $1, updated_by = $2, updated_at = NOW()
			WHERE id = $3
			RETURNING id, code, name, capacity, status, is_active
		`, req.Status, actor.UserID, tableID).Scan(
			&updated.ID, &updated.Code, &updated.Name, &updated.Capacity, &updated.Status, &updated.IsActive,
		)
		if err != nil {
			return err
		}

		return m.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "table.update_status",
			EntityType:    "table",
			EntityID:      tableID.String(),
			Reason:        strings.TrimSpace(req.Reason),
			Source:        "CASHIER_POS",
			OldValue:      map[string]string{"status": oldStatus},
			NewValue:      map[string]string{"status": updated.Status},
			CorrelationID: corrID,
		})
	})
	if err == nil && m.broker != nil {
		m.broker.Publish("table.updated", tableID.String())
	}
	return updated, err
}

func (m *ManagementService) CloseSession(ctx context.Context, tableID uuid.UUID, req CloseSessionRequest, actor auth.Principal, corrID string) error {
	if req.Force {
		if !actor.HasPermission("table.force_close_session") {
			return httpserver.NewAppError(http.StatusForbidden, "FORBIDDEN", "Force close sesi meja hanya diperbolehkan untuk Owner.")
		}
		if strings.TrimSpace(req.Reason) == "" {
			return httpserver.NewAppError(http.StatusBadRequest, "REASON_REQUIRED", "Force close wajib menyertakan alasan.")
		}
	}

	err := m.svc.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var sessionID uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT id FROM table_sessions
			WHERE table_id = $1 AND status = 'ACTIVE'
			FOR UPDATE
		`, tableID).Scan(&sessionID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpserver.NewAppError(http.StatusConflict, "NO_ACTIVE_SESSION", "Meja ini tidak memiliki sesi aktif.")
			}
			return err
		}

		if !req.Force {
			var unresolvedCount int
			err = tx.QueryRow(ctx, `
				SELECT COUNT(*)
				FROM orders
				WHERE table_session_id = $1
				  AND status != 'CANCELLED'
				  AND (status != 'SERVED' OR payment_status != 'PAID')
			`, sessionID).Scan(&unresolvedCount)
			if err != nil {
				return err
			}
			if unresolvedCount > 0 {
				return httpserver.NewAppError(
					http.StatusConflict,
					"SESSION_HAS_UNRESOLVED_ORDERS",
					"Sesi tidak dapat ditutup karena masih ada pesanan aktif atau tagihan yang belum lunas.",
				)
			}
		}

		newSessionStatus := "CLOSED"
		auditAction := "table.close_session"
		if req.Force {
			newSessionStatus = "FORCE_CLOSED"
			auditAction = "table.force_close_session"
		}

		_, err = tx.Exec(ctx, `
			UPDATE table_sessions
			SET status = $1, closed_at = NOW(), closed_by = $2, close_reason = $3, updated_at = NOW()
			WHERE id = $4
		`, newSessionStatus, actor.UserID, strings.TrimSpace(req.Reason), sessionID)
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `
			UPDATE tables
			SET status = 'NEEDS_CLEANING', updated_by = $1, updated_at = NOW()
			WHERE id = $2
		`, actor.UserID, tableID)
		if err != nil {
			return err
		}

		return m.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        auditAction,
			EntityType:    "table_session",
			EntityID:      sessionID.String(),
			Reason:        strings.TrimSpace(req.Reason),
			Source:        "CASHIER_POS",
			OldValue:      map[string]string{"status": "ACTIVE", "table_id": tableID.String()},
			NewValue:      map[string]string{"status": newSessionStatus, "table_status": "NEEDS_CLEANING"},
			CorrelationID: corrID,
		})
	})
	if err == nil && m.broker != nil {
		m.broker.Publish("table.updated", tableID.String())
	}
	return err
}

func (m *ManagementService) MoveSession(ctx context.Context, fromTableID uuid.UUID, req MoveSessionRequest, actor auth.Principal, corrID string) error {
	if fromTableID == req.TargetTableID {
		return httpserver.NewAppError(http.StatusBadRequest, "SAME_TABLE", "Meja tujuan harus berbeda dari meja asal.")
	}

	err := m.svc.txm.WithTx(ctx, func(tx pgx.Tx) error {
		// Lock both tables in deterministic UUID order to prevent deadlocks
		first, second := fromTableID, req.TargetTableID
		if first.String() > second.String() {
			first, second = second, first
		}
		if _, err := tx.Exec(ctx, `SELECT id FROM tables WHERE id IN ($1, $2) ORDER BY id FOR UPDATE`, first, second); err != nil {
			return err
		}

		var targetStatus string
		var targetActive bool
		err := tx.QueryRow(ctx, `SELECT status, is_active FROM tables WHERE id = $1`, req.TargetTableID).Scan(&targetStatus, &targetActive)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpserver.NewAppError(http.StatusNotFound, "TARGET_TABLE_NOT_FOUND", "Meja tujuan tidak ditemukan.")
			}
			return err
		}
		if !targetActive || targetStatus != "AVAILABLE" {
			return httpserver.NewAppError(http.StatusConflict, "TARGET_TABLE_UNAVAILABLE", "Meja tujuan harus berstatus AVAILABLE.")
		}

		var sessionID uuid.UUID
		err = tx.QueryRow(ctx, `
			SELECT id FROM table_sessions
			WHERE table_id = $1 AND status = 'ACTIVE'
			FOR UPDATE
		`, fromTableID).Scan(&sessionID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpserver.NewAppError(http.StatusConflict, "NO_ACTIVE_SESSION", "Meja asal tidak memiliki sesi aktif.")
			}
			return err
		}

		if _, err := tx.Exec(ctx, `UPDATE table_sessions SET table_id = $1, updated_at = NOW() WHERE id = $2`, req.TargetTableID, sessionID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE orders SET table_id = $1, updated_at = NOW() WHERE table_session_id = $2`, req.TargetTableID, sessionID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE tables SET status = 'NEEDS_CLEANING', updated_by = $1, updated_at = NOW() WHERE id = $2`, actor.UserID, fromTableID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE tables SET status = 'OCCUPIED', updated_by = $1, updated_at = NOW() WHERE id = $2`, actor.UserID, req.TargetTableID); err != nil {
			return err
		}

		return m.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "table.move_session",
			EntityType:    "table_session",
			EntityID:      sessionID.String(),
			Reason:        strings.TrimSpace(req.Reason),
			Source:        "CASHIER_POS",
			OldValue:      map[string]string{"table_id": fromTableID.String()},
			NewValue:      map[string]string{"table_id": req.TargetTableID.String()},
			CorrelationID: corrID,
		})
	})

	if err == nil && m.broker != nil {
		m.broker.Publish("table.updated", fromTableID.String())
		m.broker.Publish("table.updated", req.TargetTableID.String())
		m.broker.Publish("order.updated", "")
	}
	return err
}

type ManagementHandler struct {
	svc *ManagementService
}

func NewManagementHandler(svc *ManagementService) *ManagementHandler {
	return &ManagementHandler{svc: svc}
}

func (h *ManagementHandler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	tableID, err := uuid.Parse(chi.URLParam(r, "tableID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_TABLE_ID", "ID meja tidak valid.", nil)
		return
	}
	var req UpdateStatusRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	updated, err := h.svc.UpdateStatus(r.Context(), tableID, req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, updated)
}

func (h *ManagementHandler) CloseSession(w http.ResponseWriter, r *http.Request) {
	tableID, err := uuid.Parse(chi.URLParam(r, "tableID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_TABLE_ID", "ID meja tidak valid.", nil)
		return
	}
	var req CloseSessionRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	if err := h.svc.CloseSession(r.Context(), tableID, req, actor, httpserver.CorrelationID(r.Context())); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]bool{"closed": true})
}

func (h *ManagementHandler) MoveSession(w http.ResponseWriter, r *http.Request) {
	tableID, err := uuid.Parse(chi.URLParam(r, "tableID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_TABLE_ID", "ID meja tidak valid.", nil)
		return
	}
	var req MoveSessionRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	if err := h.svc.MoveSession(r.Context(), tableID, req, actor, httpserver.CorrelationID(r.Context())); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]bool{"moved": true})
}
