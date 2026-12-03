package ordering

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/audit"
	"warkoporder/internal/auth"
	"warkoporder/internal/cashier"
	"warkoporder/internal/inventory"
	"warkoporder/internal/menu"
	"warkoporder/internal/platform/httpserver"
	"warkoporder/internal/platform/realtime"
	"warkoporder/internal/platform/security"
)

type CreateWalkInOrderRequest struct {
	OrderType      string                 `json:"order_type" validate:"required,oneof=DINE_IN TAKEAWAY"`
	TableID        *uuid.UUID             `json:"table_id"`
	PaymentMethod  string                 `json:"payment_method" validate:"required,oneof=QRIS CASH"`
	PayCashNow     bool                   `json:"pay_cash_now"`
	ReceivedAmount float64                `json:"received_amount" validate:"gte=0"`
	CustomerName   string                 `json:"customer_name" validate:"max=80"`
	CustomerNote   string                 `json:"customer_note" validate:"max=300"`
	Items          []CreateOrderItemInput `json:"items" validate:"required,min=1,max=50,dive"`
}

type ConfirmCashRequest struct {
	ReceivedAmount float64 `json:"received_amount" validate:"required,gt=0"`
	AllocateAmount float64 `json:"allocate_amount" validate:"gte=0"`
	Note           string  `json:"note" validate:"max=200"`
}

type ConfirmCashResponse struct {
	PaymentID      uuid.UUID `json:"payment_id"`
	PaymentNumber  string    `json:"payment_number"`
	OrderID        uuid.UUID `json:"order_id"`
	TotalAmount    float64   `json:"total_amount"`
	AllocatedNow   float64   `json:"allocated_now"`
	RemainingAfter float64   `json:"remaining_after"`
	ReceivedAmount float64   `json:"received_amount"`
	ChangeAmount   float64   `json:"change_amount"`
	OrderStatus    string    `json:"order_status"`
	PaymentStatus  string    `json:"payment_status"`
}

type CancelOrderRequest struct {
	Reason string `json:"reason" validate:"required,min=3,max=300"`
}

// AttachBroker wires the SSE realtime broker to publish order & payment events.
func (s *Service) AttachBroker(broker *realtime.Broker) {
	s.broker = broker
}

func (s *Service) CreateWalkInOrder(ctx context.Context, req CreateWalkInOrderRequest, actor auth.Principal, corrID string) (OrderView, error) {
	if req.OrderType == "DINE_IN" && req.TableID == nil {
		return OrderView{}, httpserver.NewAppError(http.StatusBadRequest, "TABLE_REQUIRED", "Pesanan makan di tempat wajib memilih meja.")
	}

	var result OrderView
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		settings, err := s.storeRepo.Get(ctx, tx)
		if err != nil {
			return err
		}

		var tableID *uuid.UUID
		var tableSessionID *uuid.UUID
		var tableCode, tableName string

		if req.OrderType == "DINE_IN" && req.TableID != nil {
			sessID, err := s.tableRepo.GetOrCreateActiveSession(ctx, tx, *req.TableID, "CASHIER_WALK_IN")
			if err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT code, name FROM tables WHERE id = $1`, *req.TableID).Scan(&tableCode, &tableName); err != nil {
				return err
			}
			tableID = req.TableID
			tableSessionID = &sessID
		}

		catalog, err := s.menuRepo.GetPublicCatalog(ctx, tx)
		if err != nil {
			return err
		}
		menuMap := make(map[uuid.UUID]menu.MenuItem, len(catalog.Menus))
		for _, m := range catalog.Menus {
			menuMap[m.ID] = m
		}

		preparedItems, subtotal, err := validateAndPrepareItems(req.Items, menuMap)
		if err != nil {
			return err
		}

		pricing := CalculateOrderTotals(subtotal, 0, req.OrderType, settings)

		payNow := req.PaymentMethod == "CASH" && req.PayCashNow
		if payNow && req.ReceivedAmount < pricing.TotalAmount {
			return httpserver.NewAppError(http.StatusBadRequest, "INSUFFICIENT_CASH", "Uang tunai yang diterima kurang dari total tagihan.")
		}

		initialStatus := "NEW"
		paymentStatus := "UNPAID"
		var expiresAt *time.Time
		if payNow {
			paymentStatus = "PAID"
			initialStatus = "NEW"
		} else if req.PaymentMethod == "QRIS" {
			exp := time.Now().UTC().Add(time.Duration(settings.QRISExpiryMinutes) * time.Minute)
			expiresAt = &exp
			if settings.RequirePaymentBeforeKitchenQRIS {
				initialStatus = "WAITING_PAYMENT"
			}
		} else {
			exp := time.Now().UTC().Add(time.Duration(settings.CashExpiryMinutes) * time.Minute)
			expiresAt = &exp
			if settings.RequirePaymentBeforeKitchenCash {
				initialStatus = "WAITING_PAYMENT"
			}
		}

		orderNumber := generateOrderNumber()
		rawOrderToken, err := security.GenerateRandomToken(24)
		if err != nil {
			return err
		}
		orderTokenHash := security.HashToken(rawOrderToken)

		var orderID uuid.UUID
		var createdAt time.Time
		err = tx.QueryRow(ctx, `
			INSERT INTO orders (
				order_number, order_token_hash, order_type, source,
				table_id, table_session_id, customer_name, customer_note,
				status, payment_status, payment_method,
				subtotal_amount, discount_amount,
				tax_rate_percent, tax_amount,
				service_charge_percent, service_charge_amount,
				packaging_fee_amount, total_amount,
				expires_at, created_by
			) VALUES (
				$1, $2, $3, 'CASHIER_WALK_IN',
				$4, $5, $6, $7,
				$8, $9, $10,
				$11, $12,
				$13, $14,
				$15, $16,
				$17, $18,
				$19, $20
			)
			RETURNING id, created_at
		`,
			orderNumber, orderTokenHash, req.OrderType,
			tableID, tableSessionID, strings.TrimSpace(req.CustomerName), strings.TrimSpace(req.CustomerNote),
			initialStatus, paymentStatus, req.PaymentMethod,
			pricing.SubtotalAmount, pricing.DiscountAmount,
			pricing.TaxRatePercent, pricing.TaxAmount,
			pricing.ServiceChargePercent, pricing.ServiceChargeAmount,
			pricing.PackagingFeeAmount, pricing.TotalAmount,
			expiresAt, actor.UserID,
		).Scan(&orderID, &createdAt)
		if err != nil {
			return err
		}

		itemViews := make([]OrderItemView, 0, len(preparedItems))
		var acceptedAt *time.Time
		if initialStatus == "NEW" {
			now := time.Now().UTC()
			acceptedAt = &now
		}
		for _, pi := range preparedItems {
			var itemID uuid.UUID
			err := tx.QueryRow(ctx, `
				INSERT INTO order_items (
					order_id, menu_id, menu_name_snapshot, base_price_snapshot,
					quantity, modifiers_total_snapshot, line_subtotal,
					discount_amount, tax_amount, final_amount,
					item_note, status, prep_time_minutes_snapshot, accepted_at
				) VALUES (
					$1, $2, $3, $4,
					$5, $6, $7,
					0, 0, $7,
					$8, 'NEW', $9, $10
				)
				RETURNING id
			`,
				orderID, pi.menuID, pi.menuName, pi.basePrice,
				pi.quantity, pi.modifiersTotal, pi.lineSubtotal,
				pi.itemNote, pi.prepTimeMinutes, acceptedAt,
			).Scan(&itemID)
			if err != nil {
				return err
			}

			modViews := make([]OrderItemModifierView, 0, len(pi.modifiers))
			for _, pm := range pi.modifiers {
				var modID uuid.UUID
				err := tx.QueryRow(ctx, `
					INSERT INTO order_items_modifiers (
						order_item_id, modifier_group_id, modifier_option_id,
						group_name_snapshot, option_name_snapshot, price_delta_snapshot
					) VALUES ($1, $2, $3, $4, $5, $6)
					RETURNING id
				`, itemID, pm.groupID, pm.optionID, pm.groupName, pm.optionName, pm.priceDelta).Scan(&modID)
				if err != nil {
					return err
				}
				modViews = append(modViews, OrderItemModifierView{
					ID:         modID,
					GroupName:  pm.groupName,
					OptionName: pm.optionName,
					PriceDelta: pm.priceDelta,
				})
			}

			modOptIDs := make([]uuid.UUID, 0, len(pi.modifiers))
			for _, pm := range pi.modifiers {
				modOptIDs = append(modOptIDs, pm.optionID)
			}
			if err := inventory.ReserveForOrderItemTx(ctx, tx, orderID, itemID, pi.menuID, pi.quantity, modOptIDs, settings.AllowNegativeStock); err != nil {
				return err
			}

			itemViews = append(itemViews, OrderItemView{
				ID:              itemID,
				MenuID:          pi.menuID,
				MenuName:        pi.menuName,
				BasePrice:       pi.basePrice,
				Quantity:        pi.quantity,
				ModifiersTotal:  pi.modifiersTotal,
				LineSubtotal:    pi.lineSubtotal,
				FinalAmount:     pi.lineSubtotal,
				ItemNote:        pi.itemNote,
				Status:          "NEW",
				PrepTimeMinutes: pi.prepTimeMinutes,
				Modifiers:       modViews,
			})
		}

		if payNow {
			payNum := generatePaymentNumber()
			change := roundRupiah(req.ReceivedAmount - pricing.TotalAmount)
			var paymentID uuid.UUID
			err = tx.QueryRow(ctx, `
				INSERT INTO payments (
					payment_number, method, amount, received_amount, change_amount,
					status, note, confirmed_by, confirmed_at
				) VALUES ($1, 'CASH', $2, $3, $4, 'SUCCESS', 'Walk-in cash payment', $5, NOW())
				RETURNING id
			`, payNum, pricing.TotalAmount, req.ReceivedAmount, change, actor.UserID).Scan(&paymentID)
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO payment_allocations (payment_id, order_id, allocated_amount)
				VALUES ($1, $2, $3)
			`, paymentID, orderID, pricing.TotalAmount)
			if err != nil {
				return err
			}
			cashier.RecordCashSaleOnOpenShiftTx(ctx, tx, pricing.TotalAmount, paymentID, "Walk-in "+orderNumber, actor.UserID)
		}

		if err := s.auditRec.RecordOrderStatus(ctx, tx, audit.OrderStatusLog{
			OrderID:       orderID,
			OldStatus:     "",
			NewStatus:     initialStatus,
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Source:        "CASHIER_WALK_IN",
			CorrelationID: corrID,
		}); err != nil {
			return err
		}

		result = OrderView{
			ID:                   orderID,
			OrderNumber:          orderNumber,
			OrderToken:           rawOrderToken,
			OrderType:            req.OrderType,
			Source:               "CASHIER_WALK_IN",
			TableCode:            tableCode,
			TableName:            tableName,
			TableSessionID:       tableSessionID,
			CustomerName:         strings.TrimSpace(req.CustomerName),
			CustomerNote:         strings.TrimSpace(req.CustomerNote),
			Status:               initialStatus,
			PaymentStatus:        paymentStatus,
			PaymentMethod:        req.PaymentMethod,
			SubtotalAmount:       pricing.SubtotalAmount,
			DiscountAmount:       pricing.DiscountAmount,
			TaxRatePercent:       pricing.TaxRatePercent,
			TaxAmount:            pricing.TaxAmount,
			ServiceChargePercent: pricing.ServiceChargePercent,
			ServiceChargeAmount:  pricing.ServiceChargeAmount,
			PackagingFeeAmount:   pricing.PackagingFeeAmount,
			TotalAmount:          pricing.TotalAmount,
			ExpiresAt:            expiresAt,
			CreatedAt:            createdAt,
			Items:                itemViews,
		}
		return nil
	})

	if err == nil && s.broker != nil {
		s.broker.Publish("order.created", result.ID.String())
		if result.TableCode != "" {
			s.broker.Publish("table.updated", result.TableCode)
		}
	}
	return result, err
}

func (s *Service) ConfirmCashPayment(ctx context.Context, orderID uuid.UUID, req ConfirmCashRequest, actor auth.Principal, corrID string) (ConfirmCashResponse, error) {
	var resp ConfirmCashResponse
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var oldOrderStatus, oldPayStatus, orderType string
		var tableID, tableSessionID *uuid.UUID
		var totalAmount float64
		err := tx.QueryRow(ctx, `
			SELECT status, payment_status, order_type, table_id, table_session_id, total_amount::float8
			FROM orders
			WHERE id = $1
			FOR UPDATE
		`, orderID).Scan(&oldOrderStatus, &oldPayStatus, &orderType, &tableID, &tableSessionID, &totalAmount)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpserver.NewAppError(http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan.")
			}
			return err
		}

		if oldOrderStatus == "CANCELLED" {
			return httpserver.NewAppError(http.StatusConflict, "ORDER_CANCELLED", "Pesanan sudah dibatalkan dan tidak dapat dikonfirmasi bayar.")
		}
		if oldPayStatus == "PAID" {
			return httpserver.NewAppError(http.StatusConflict, "ALREADY_PAID", "Pesanan ini sudah lunas.")
		}

		var alreadyPaid float64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(allocated_amount)::float8, 0) FROM payment_allocations WHERE order_id = $1`, orderID).Scan(&alreadyPaid); err != nil {
			return err
		}
		remaining := roundRupiah(totalAmount - alreadyPaid)
		if remaining <= 0 {
			return httpserver.NewAppError(http.StatusConflict, "ALREADY_PAID", "Sisa tagihan sudah 0.")
		}

		allocateNow := remaining
		if req.AllocateAmount > 0 {
			if req.AllocateAmount > remaining+0.01 {
				return httpserver.NewAppError(http.StatusBadRequest, "EXCEEDS_REMAINING", "Nominal alokasi melebihi sisa tagihan.")
			}
			allocateNow = roundRupiah(req.AllocateAmount)
		}

		if req.ReceivedAmount < allocateNow {
			return httpserver.NewAppError(http.StatusBadRequest, "INSUFFICIENT_CASH", "Nominal tunai diterima kurang dari tagihan yang dibayarkan.")
		}

		change := roundRupiah(req.ReceivedAmount - allocateNow)
		payNum := generatePaymentNumber()
		var paymentID uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO payments (
				payment_number, method, amount, received_amount, change_amount,
				status, note, confirmed_by, confirmed_at
			) VALUES ($1, 'CASH', $2, $3, $4, 'SUCCESS', $5, $6, NOW())
			RETURNING id
		`, payNum, allocateNow, req.ReceivedAmount, change, strings.TrimSpace(req.Note), actor.UserID).Scan(&paymentID)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO payment_allocations (payment_id, order_id, allocated_amount)
			VALUES ($1, $2, $3)
		`, paymentID, orderID, allocateNow); err != nil {
			return err
		}
		cashier.RecordCashSaleOnOpenShiftTx(ctx, tx, allocateNow, paymentID, "Cash "+payNum, actor.UserID)

		newPaidTotal := roundRupiah(alreadyPaid + allocateNow)
		newPayStatus := "PARTIALLY_PAID"
		remainingAfter := roundRupiah(totalAmount - newPaidTotal)
		if remainingAfter <= 0.01 {
			newPayStatus = "PAID"
			remainingAfter = 0
		}

		newOrderStatus := oldOrderStatus
		if newPayStatus == "PAID" && oldOrderStatus == "WAITING_PAYMENT" {
			newOrderStatus = "NEW"
			// Pattern 2: Attach/occupy table session & reserve stock now that payment is confirmed
			if orderType == "DINE_IN" && tableID != nil && tableSessionID == nil {
				sessID, err := s.tableRepo.GetOrCreateActiveSession(ctx, tx, *tableID, "CUSTOMER_QR")
				if err != nil {
					return err
				}
				tableSessionID = &sessID
			}
			settings, _ := s.storeRepo.Get(ctx, tx)
			if err := inventory.ReserveOrderItemsByOrderTx(ctx, tx, orderID, settings.AllowNegativeStock); err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `
				UPDATE order_items
				SET accepted_at = COALESCE(accepted_at, NOW()), updated_at = NOW()
				WHERE order_id = $1 AND status = 'NEW'
			`, orderID)
		}

		_, err = tx.Exec(ctx, `
			UPDATE orders
			SET payment_status = $1, status = $2, table_session_id = COALESCE($3, table_session_id), updated_at = NOW()
			WHERE id = $4
		`, newPayStatus, newOrderStatus, tableSessionID, orderID)
		if err != nil {
			return err
		}

		if newOrderStatus != oldOrderStatus {
			if err := s.auditRec.RecordOrderStatus(ctx, tx, audit.OrderStatusLog{
				OrderID:       orderID,
				OldStatus:     oldOrderStatus,
				NewStatus:     newOrderStatus,
				ActorType:     "STAFF",
				ActorID:       &actor.UserID,
				Reason:        "Konfirmasi pembayaran tunai",
				Source:        "CASHIER_POS",
				CorrelationID: corrID,
			}); err != nil {
				return err
			}
		}

		if err := s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "payment.confirm_cash",
			EntityType:    "payment",
			EntityID:      paymentID.String(),
			Reason:        strings.TrimSpace(req.Note),
			Source:        "CASHIER_POS",
			OldValue:      map[string]any{"order_id": orderID, "payment_status": oldPayStatus},
			NewValue:      map[string]any{"payment_number": payNum, "allocated": allocateNow, "received": req.ReceivedAmount, "change": change, "payment_status": newPayStatus},
			CorrelationID: corrID,
		}); err != nil {
			return err
		}

		resp = ConfirmCashResponse{
			PaymentID:      paymentID,
			PaymentNumber:  payNum,
			OrderID:        orderID,
			TotalAmount:    totalAmount,
			AllocatedNow:   allocateNow,
			RemainingAfter: remainingAfter,
			ReceivedAmount: req.ReceivedAmount,
			ChangeAmount:   change,
			OrderStatus:    newOrderStatus,
			PaymentStatus:  newPayStatus,
		}
		return nil
	})

	if err == nil && s.broker != nil {
		s.broker.Publish("payment.confirmed", orderID.String())
		s.broker.Publish("order.updated", orderID.String())
	}
	return resp, err
}

func (s *Service) CancelOrder(ctx context.Context, orderID uuid.UUID, req CancelOrderRequest, actor auth.Principal, corrID string) error {
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var oldStatus string
		err := tx.QueryRow(ctx, `SELECT status FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&oldStatus)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpserver.NewAppError(http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan.")
			}
			return err
		}
		if oldStatus == "CANCELLED" {
			return httpserver.NewAppError(http.StatusConflict, "ALREADY_CANCELLED", "Pesanan sudah dibatalkan.")
		}

		// Inspect item production statuses (Section 10.2)
		rows, err := tx.Query(ctx, `SELECT status FROM order_items WHERE order_id = $1 FOR UPDATE`, orderID)
		if err != nil {
			return err
		}
		hasCooking := false
		hasReadyOrServed := false
		for rows.Next() {
			var st string
			if err := rows.Scan(&st); err != nil {
				rows.Close()
				return err
			}
			if st == "COOKING" {
				hasCooking = true
			}
			if st == "READY" || st == "SERVED" {
				hasReadyOrServed = true
			}
		}
		rows.Close()

		if hasReadyOrServed {
			return httpserver.NewAppError(
				http.StatusConflict,
				"ITEMS_ALREADY_READY",
				"Pesanan memiliki item yang sudah READY/SERVED dan tidak dapat dibatalkan langsung. Gunakan prosedur retur/refund.",
			)
		}
		if hasCooking && actor.RoleCode != "OWNER" && actor.RoleCode != "DEVELOPER" {
			return httpserver.NewAppError(
				http.StatusForbidden,
				"OWNER_APPROVAL_REQUIRED",
				"Pesanan sedang dimasak. Pembatalan memerlukan approval Owner.",
			)
		}

		reason := strings.TrimSpace(req.Reason)
		if _, err := tx.Exec(ctx, `
			UPDATE order_items
			SET status = 'CANCELLED', cancelled_at = NOW(), cancel_reason = $1, updated_at = NOW()
			WHERE order_id = $2 AND status != 'CANCELLED'
		`, reason, orderID); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE orders
			SET status = 'CANCELLED', updated_at = NOW()
			WHERE id = $1
		`, orderID); err != nil {
			return err
		}

		// Release any ACTIVE stock reservations for items cancelled before cooking (AC-13)
		if err := inventory.ReleaseOrderReservationsTx(ctx, tx, orderID); err != nil {
			return err
		}

		if err := s.auditRec.RecordOrderStatus(ctx, tx, audit.OrderStatusLog{
			OrderID:       orderID,
			OldStatus:     oldStatus,
			NewStatus:     "CANCELLED",
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Reason:        reason,
			Source:        "CASHIER_POS",
			CorrelationID: corrID,
		}); err != nil {
			return err
		}

		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "order.cancel",
			EntityType:    "order",
			EntityID:      orderID.String(),
			Reason:        reason,
			Source:        "CASHIER_POS",
			OldValue:      map[string]any{"status": oldStatus, "had_cooking_items": hasCooking},
			NewValue:      map[string]any{"status": "CANCELLED"},
			CorrelationID: corrID,
		})
	})

	if err == nil && s.broker != nil {
		s.broker.Publish("order.updated", orderID.String())
	}
	return err
}

func validateAndPrepareItems(inputs []CreateOrderItemInput, menuMap map[uuid.UUID]menu.MenuItem) ([]preparedItem, float64, error) {
	preparedItems := make([]preparedItem, 0, len(inputs))
	subtotal := 0.0

	for _, in := range inputs {
		m, ok := menuMap[in.MenuID]
		if !ok {
			return nil, 0, httpserver.NewAppError(http.StatusBadRequest, "MENU_NOT_FOUND", "Salah satu menu tidak ditemukan atau sudah dinonaktifkan.")
		}
		if !m.IsAvailable {
			return nil, 0, httpserver.NewAppError(http.StatusConflict, "MENU_UNAVAILABLE", fmt.Sprintf("Menu '%s' sedang habis.", m.Name))
		}

		selectedSet := make(map[uuid.UUID]bool, len(in.ModifierOptionIDs))
		for _, oid := range in.ModifierOptionIDs {
			selectedSet[oid] = true
		}

		var chosenMods []preparedModifier
		modSum := 0.0
		matchedSelected := 0

		for _, grp := range m.ModifierGroups {
			groupCount := 0
			for _, opt := range grp.Options {
				if selectedSet[opt.ID] {
					if !opt.IsAvailable {
						return nil, 0, httpserver.NewAppError(http.StatusConflict, "MODIFIER_UNAVAILABLE", fmt.Sprintf("Pilihan '%s' pada '%s' sedang tidak tersedia.", opt.Name, m.Name))
					}
					groupCount++
					matchedSelected++
					modSum += opt.PriceDelta
					chosenMods = append(chosenMods, preparedModifier{
						groupID:    grp.ID,
						optionID:   opt.ID,
						groupName:  grp.Name,
						optionName: opt.Name,
						priceDelta: opt.PriceDelta,
					})
				}
			}
			if grp.IsRequired && groupCount < grp.MinSelect {
				return nil, 0, httpserver.NewAppError(http.StatusBadRequest, "MODIFIER_REQUIRED", fmt.Sprintf("Pilihan '%s' wajib dipilih minimal %d untuk %s.", grp.Name, grp.MinSelect, m.Name))
			}
			if groupCount > grp.MaxSelect {
				return nil, 0, httpserver.NewAppError(http.StatusBadRequest, "MODIFIER_LIMIT_EXCEEDED", fmt.Sprintf("Pilihan '%s' maksimal %d untuk %s.", grp.Name, grp.MaxSelect, m.Name))
			}
		}

		if matchedSelected != len(selectedSet) {
			return nil, 0, httpserver.NewAppError(http.StatusBadRequest, "INVALID_MODIFIER", fmt.Sprintf("Terdapat modifier yang tidak valid untuk menu '%s'.", m.Name))
		}

		lineSubtotal := (m.BasePrice + modSum) * float64(in.Quantity)
		subtotal += lineSubtotal

		preparedItems = append(preparedItems, preparedItem{
			menuID:          m.ID,
			menuName:        m.Name,
			basePrice:       m.BasePrice,
			quantity:        in.Quantity,
			modifiersTotal:  modSum,
			lineSubtotal:    lineSubtotal,
			prepTimeMinutes: m.PrepTimeMinutes,
			itemNote:        strings.TrimSpace(in.ItemNote),
			modifiers:       chosenMods,
		})
	}

	return preparedItems, subtotal, nil
}

func generatePaymentNumber() string {
	return strings.Replace(generateOrderNumber(), "WK-", "PAY-", 1)
}

func (h *Handler) CreateWalkInOrder(w http.ResponseWriter, r *http.Request) {
	var req CreateWalkInOrderRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	order, err := h.svc.CreateWalkInOrder(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, order)
}

func (h *Handler) ConfirmCashPayment(w http.ResponseWriter, r *http.Request) {
	orderID, err := uuid.Parse(chi.URLParam(r, "orderID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_ORDER_ID", "ID pesanan tidak valid.", nil)
		return
	}
	var req ConfirmCashRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	resp, err := h.svc.ConfirmCashPayment(r.Context(), orderID, req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, resp)
}

func (h *Handler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	orderID, err := uuid.Parse(chi.URLParam(r, "orderID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_ORDER_ID", "ID pesanan tidak valid.", nil)
		return
	}
	var req CancelOrderRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	if err := h.svc.CancelOrder(r.Context(), orderID, req, actor, httpserver.CorrelationID(r.Context())); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]bool{"cancelled": true})
}
