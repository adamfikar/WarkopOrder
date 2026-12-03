package kitchen

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/audit"
	"warkoporder/internal/auth"
	"warkoporder/internal/inventory"
	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
	"warkoporder/internal/platform/realtime"
)

type QueueItemModifier struct {
	GroupName  string `json:"group_name"`
	OptionName string `json:"option_name"`
}

type QueueItem struct {
	ID               uuid.UUID           `json:"id"`
	OrderID          uuid.UUID           `json:"order_id"`
	MenuName         string              `json:"menu_name"`
	Quantity         int                 `json:"quantity"`
	ItemNote         string              `json:"item_note"`
	Status           string              `json:"status"`
	PrepTimeMinutes  int                 `json:"prep_time_minutes"`
	AcceptedAt       *time.Time          `json:"accepted_at,omitempty"`
	CookingStartedAt *time.Time          `json:"cooking_started_at,omitempty"`
	ReadyAt          *time.Time          `json:"ready_at,omitempty"`
	ServedAt         *time.Time          `json:"served_at,omitempty"`
	Modifiers        []QueueItemModifier `json:"modifiers"`
}

type QueueTicket struct {
	OrderID       uuid.UUID   `json:"order_id"`
	OrderNumber   string      `json:"order_number"`
	OrderType     string      `json:"order_type"`
	TableCode     string      `json:"table_code,omitempty"`
	TableName     string      `json:"table_name,omitempty"`
	CustomerName  string      `json:"customer_name"`
	CustomerNote  string      `json:"customer_note"`
	OrderStatus   string      `json:"order_status"`
	PaymentStatus string      `json:"payment_status"`
	CreatedAt     time.Time   `json:"created_at"`
	Items         []QueueItem `json:"items"`
}

type UpdateItemStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=COOKING READY SERVED"`
}

type UpdateItemStatusResponse struct {
	ItemID      uuid.UUID `json:"item_id"`
	OrderID     uuid.UUID `json:"order_id"`
	ItemStatus  string    `json:"item_status"`
	OrderStatus string    `json:"order_status"`
}

// ValidateItemTransition enforces strict forward KDS item state transitions (Section 8.4 & 10).
func ValidateItemTransition(current, target string) bool {
	switch current {
	case "NEW":
		return target == "COOKING"
	case "COOKING":
		return target == "READY"
	case "READY":
		return target == "SERVED"
	default:
		return false
	}
}

// DeriveOrderStatus computes the order header status from its item statuses (Section 8.1).
func DeriveOrderStatus(itemStatuses []string) string {
	active := make([]string, 0, len(itemStatuses))
	for _, st := range itemStatuses {
		if st != "CANCELLED" {
			active = append(active, st)
		}
	}
	if len(active) == 0 {
		return "CANCELLED"
	}

	allServed := true
	allReadyOrServed := true
	anyCooking := false
	for _, st := range active {
		if st != "SERVED" {
			allServed = false
		}
		if st != "READY" && st != "SERVED" {
			allReadyOrServed = false
		}
		if st == "COOKING" {
			anyCooking = true
		}
	}

	if allServed {
		return "SERVED"
	}
	if anyCooking {
		return "COOKING"
	}
	if allReadyOrServed {
		return "READY"
	}
	return "NEW"
}

type Service struct {
	txm      *database.TxManager
	auditRec *audit.Recorder
	broker   *realtime.Broker
}

func NewService(txm *database.TxManager, auditRec *audit.Recorder, broker *realtime.Broker) *Service {
	return &Service{txm: txm, auditRec: auditRec, broker: broker}
}

func (s *Service) GetQueue(ctx context.Context) ([]QueueTicket, error) {
	pool := s.txm.Pool()
	rows, err := pool.Query(ctx, `
		SELECT
			o.id, o.order_number, o.order_type,
			COALESCE(t.code, ''), COALESCE(t.name, ''),
			o.customer_name, o.customer_note, o.status, o.payment_status, o.created_at
		FROM orders o
		LEFT JOIN tables t ON t.id = o.table_id
		WHERE o.status IN ('NEW', 'COOKING', 'READY')
		ORDER BY o.created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tickets := make([]QueueTicket, 0)
	ticketIdx := make(map[uuid.UUID]int)
	orderIDs := make([]uuid.UUID, 0)
	for rows.Next() {
		var tk QueueTicket
		if err := rows.Scan(
			&tk.OrderID, &tk.OrderNumber, &tk.OrderType,
			&tk.TableCode, &tk.TableName,
			&tk.CustomerName, &tk.CustomerNote, &tk.OrderStatus, &tk.PaymentStatus, &tk.CreatedAt,
		); err != nil {
			return nil, err
		}
		tk.Items = make([]QueueItem, 0)
		ticketIdx[tk.OrderID] = len(tickets)
		orderIDs = append(orderIDs, tk.OrderID)
		tickets = append(tickets, tk)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(orderIDs) == 0 {
		return tickets, nil
	}

	itemRows, err := pool.Query(ctx, `
		SELECT
			id, order_id, menu_name_snapshot, quantity, item_note, status,
			prep_time_minutes_snapshot, accepted_at, cooking_started_at, ready_at, served_at
		FROM order_items
		WHERE order_id = ANY($1) AND status != 'CANCELLED'
		ORDER BY created_at ASC
	`, orderIDs)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()

	type itemLoc struct {
		tIdx int
		iIdx int
	}
	itemMap := make(map[uuid.UUID]itemLoc)
	itemIDs := make([]uuid.UUID, 0)

	for itemRows.Next() {
		var it QueueItem
		if err := itemRows.Scan(
			&it.ID, &it.OrderID, &it.MenuName, &it.Quantity, &it.ItemNote, &it.Status,
			&it.PrepTimeMinutes, &it.AcceptedAt, &it.CookingStartedAt, &it.ReadyAt, &it.ServedAt,
		); err != nil {
			return nil, err
		}
		it.Modifiers = make([]QueueItemModifier, 0)
		if tIdx, ok := ticketIdx[it.OrderID]; ok {
			iIdx := len(tickets[tIdx].Items)
			tickets[tIdx].Items = append(tickets[tIdx].Items, it)
			itemMap[it.ID] = itemLoc{tIdx: tIdx, iIdx: iIdx}
			itemIDs = append(itemIDs, it.ID)
		}
	}
	if err := itemRows.Err(); err != nil {
		return nil, err
	}

	if len(itemIDs) > 0 {
		modRows, err := pool.Query(ctx, `
			SELECT order_item_id, group_name_snapshot, option_name_snapshot
			FROM order_items_modifiers
			WHERE order_item_id = ANY($1)
			ORDER BY created_at ASC
		`, itemIDs)
		if err != nil {
			return nil, err
		}
		defer modRows.Close()

		for modRows.Next() {
			var itemID uuid.UUID
			var m QueueItemModifier
			if err := modRows.Scan(&itemID, &m.GroupName, &m.OptionName); err != nil {
				return nil, err
			}
			if loc, ok := itemMap[itemID]; ok {
				tickets[loc.tIdx].Items[loc.iIdx].Modifiers = append(tickets[loc.tIdx].Items[loc.iIdx].Modifiers, m)
			}
		}
		if err := modRows.Err(); err != nil {
			return nil, err
		}
	}

	return tickets, nil
}

func (s *Service) UpdateItemStatus(ctx context.Context, itemID uuid.UUID, targetStatus string, actor auth.Principal, corrID string) (UpdateItemStatusResponse, error) {
	var resp UpdateItemStatusResponse
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var orderID uuid.UUID
		var oldItemStatus, oldOrderStatus string

		err := tx.QueryRow(ctx, `
			SELECT oi.order_id, oi.status, o.status
			FROM order_items oi
			JOIN orders o ON o.id = oi.order_id
			WHERE oi.id = $1
			FOR UPDATE
		`, itemID).Scan(&orderID, &oldItemStatus, &oldOrderStatus)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpserver.NewAppError(http.StatusNotFound, "ITEM_NOT_FOUND", "Item pesanan tidak ditemukan.")
			}
			return err
		}

		if oldOrderStatus == "WAITING_PAYMENT" {
			return httpserver.NewAppError(http.StatusConflict, "ORDER_WAITING_PAYMENT", "Pesanan masih menunggu pembayaran dan belum dapat diproses dapur.")
		}
		if oldOrderStatus == "CANCELLED" {
			return httpserver.NewAppError(http.StatusConflict, "ORDER_CANCELLED", "Pesanan sudah dibatalkan.")
		}
		if !ValidateItemTransition(oldItemStatus, targetStatus) {
			return httpserver.NewAppError(
				http.StatusConflict,
				"INVALID_STATUS_TRANSITION",
				"Transisi status item tidak valid dari "+oldItemStatus+" ke "+targetStatus+".",
			)
		}

		// Role ownership per Section 10: Kitchen/Owner for COOKING & READY; Cashier/Owner for SERVED
		if (targetStatus == "COOKING" || targetStatus == "READY") && actor.RoleCode == "CASHIER" {
			return httpserver.NewAppError(http.StatusForbidden, "FORBIDDEN_ROLE", "Hanya staf Dapur atau Owner yang dapat mengubah status produksi (COOKING/READY).")
		}
		if targetStatus == "SERVED" && actor.RoleCode == "KITCHEN" {
			return httpserver.NewAppError(http.StatusForbidden, "FORBIDDEN_ROLE", "Hanya Kasir/Waiter atau Owner yang dapat menandai item SERVED.")
		}

		// Conditional update with exact timestamp column
		var query string
		switch targetStatus {
		case "COOKING":
			query = `UPDATE order_items SET status = 'COOKING', accepted_at = COALESCE(accepted_at, NOW()), cooking_started_at = NOW(), updated_at = NOW() WHERE id = $1 AND status = $2`
		case "READY":
			query = `UPDATE order_items SET status = 'READY', ready_at = NOW(), updated_at = NOW() WHERE id = $1 AND status = $2`
		case "SERVED":
			query = `UPDATE order_items SET status = 'SERVED', served_at = NOW(), updated_at = NOW() WHERE id = $1 AND status = $2`
		}

		tag, err := tx.Exec(ctx, query, itemID, oldItemStatus)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpserver.NewAppError(http.StatusConflict, "CONCURRENT_UPDATE", "Status item baru saja berubah. Silakan muat ulang.")
		}

		// Convert ACTIVE stock reservation into actual SALE deduction when cooking starts (Section 11.3)
		if targetStatus == "COOKING" {
			if err := inventory.ConsumeItemReservationTx(ctx, tx, itemID, actor.UserID); err != nil {
				return err
			}
		}

		if err := s.auditRec.RecordOrderStatus(ctx, tx, audit.OrderStatusLog{
			OrderID:       orderID,
			OrderItemID:   &itemID,
			OldStatus:     oldItemStatus,
			NewStatus:     targetStatus,
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Source:        "KDS",
			CorrelationID: corrID,
		}); err != nil {
			return err
		}

		// Derive new header order status from all items
		rows, err := tx.Query(ctx, `SELECT status FROM order_items WHERE order_id = $1`, orderID)
		if err != nil {
			return err
		}
		var statuses []string
		for rows.Next() {
			var st string
			if err := rows.Scan(&st); err != nil {
				rows.Close()
				return err
			}
			statuses = append(statuses, st)
		}
		rows.Close()

		newOrderStatus := DeriveOrderStatus(statuses)
		if newOrderStatus != oldOrderStatus {
			if _, err := tx.Exec(ctx, `UPDATE orders SET status = $1, updated_at = NOW() WHERE id = $2`, newOrderStatus, orderID); err != nil {
				return err
			}
			if err := s.auditRec.RecordOrderStatus(ctx, tx, audit.OrderStatusLog{
				OrderID:       orderID,
				OldStatus:     oldOrderStatus,
				NewStatus:     newOrderStatus,
				ActorType:     "SYSTEM",
				ActorID:       &actor.UserID,
				Reason:        "Sinkronisasi otomatis dari status item KDS",
				Source:        "KDS",
				CorrelationID: corrID,
			}); err != nil {
				return err
			}
		}

		resp = UpdateItemStatusResponse{
			ItemID:      itemID,
			OrderID:     orderID,
			ItemStatus:  targetStatus,
			OrderStatus: newOrderStatus,
		}
		return nil
	})

	if err == nil && s.broker != nil {
		s.broker.Publish("order.item.updated", resp.OrderID.String())
	}
	return resp, err
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetQueue(w http.ResponseWriter, r *http.Request) {
	tickets, err := h.svc.GetQueue(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, tickets)
}

func (h *Handler) UpdateItemStatus(w http.ResponseWriter, r *http.Request) {
	itemID, err := uuid.Parse(chi.URLParam(r, "itemID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_ITEM_ID", "ID item tidak valid.", nil)
		return
	}
	var req UpdateItemStatusRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	resp, err := h.svc.UpdateItemStatus(r.Context(), itemID, req.Status, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, resp)
}
