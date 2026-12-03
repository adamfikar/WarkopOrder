package ordering

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/audit"
	"warkoporder/internal/inventory"
	"warkoporder/internal/menu"
	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
	"warkoporder/internal/platform/realtime"
	"warkoporder/internal/platform/security"
	"warkoporder/internal/store"
	"warkoporder/internal/table"
)

type CreateOrderItemInput struct {
	MenuID            uuid.UUID   `json:"menu_id" validate:"required"`
	Quantity          int         `json:"quantity" validate:"required,gte=1,lte=50"`
	ModifierOptionIDs []uuid.UUID `json:"modifier_option_ids"`
	ItemNote          string      `json:"item_note" validate:"max=200"`
}

type CreateCustomerOrderRequest struct {
	QRToken       string                 `json:"qr_token" validate:"max=128"`
	OrderType     string                 `json:"order_type" validate:"required,oneof=DINE_IN TAKEAWAY"`
	PaymentMethod string                 `json:"payment_method" validate:"required,oneof=QRIS CASH"`
	CustomerName  string                 `json:"customer_name" validate:"max=80"`
	CustomerNote  string                 `json:"customer_note" validate:"max=300"`
	Items         []CreateOrderItemInput `json:"items" validate:"required,min=1,max=50,dive"`
}

type OrderItemModifierView struct {
	ID         uuid.UUID `json:"id"`
	GroupName  string    `json:"group_name"`
	OptionName string    `json:"option_name"`
	PriceDelta float64   `json:"price_delta"`
}

type OrderItemView struct {
	ID              uuid.UUID               `json:"id"`
	MenuID          uuid.UUID               `json:"menu_id"`
	MenuName        string                  `json:"menu_name"`
	BasePrice       float64                 `json:"base_price"`
	Quantity        int                     `json:"quantity"`
	ModifiersTotal  float64                 `json:"modifiers_total"`
	LineSubtotal    float64                 `json:"line_subtotal"`
	FinalAmount     float64                 `json:"final_amount"`
	ItemNote        string                  `json:"item_note"`
	Status          string                  `json:"status"`
	PrepTimeMinutes int                     `json:"prep_time_minutes"`
	Modifiers       []OrderItemModifierView `json:"modifiers"`
}

type OrderView struct {
	ID                   uuid.UUID       `json:"id"`
	OrderNumber          string          `json:"order_number"`
	OrderToken           string          `json:"order_token,omitempty"` // Only returned on creation
	OrderType            string          `json:"order_type"`
	Source               string          `json:"source"`
	TableCode            string          `json:"table_code,omitempty"`
	TableName            string          `json:"table_name,omitempty"`
	TableSessionID       *uuid.UUID      `json:"table_session_id,omitempty"`
	CustomerName         string          `json:"customer_name"`
	CustomerNote         string          `json:"customer_note"`
	Status               string          `json:"status"`
	PaymentStatus        string          `json:"payment_status"`
	PaymentMethod        string          `json:"payment_method"`
	SubtotalAmount       float64         `json:"subtotal_amount"`
	DiscountAmount       float64         `json:"discount_amount"`
	TaxRatePercent       float64         `json:"tax_rate_percent"`
	TaxAmount            float64         `json:"tax_amount"`
	ServiceChargePercent float64         `json:"service_charge_percent"`
	ServiceChargeAmount  float64         `json:"service_charge_amount"`
	PackagingFeeAmount   float64         `json:"packaging_fee_amount"`
	TotalAmount          float64         `json:"total_amount"`
	ExpiresAt            *time.Time      `json:"expires_at,omitempty"`
	CreatedAt            time.Time       `json:"created_at"`
	Items                []OrderItemView `json:"items"`
}

type preparedModifier struct {
	groupID    uuid.UUID
	optionID   uuid.UUID
	groupName  string
	optionName string
	priceDelta float64
}

type preparedItem struct {
	menuID          uuid.UUID
	menuName        string
	basePrice       float64
	quantity        int
	modifiersTotal  float64
	lineSubtotal    float64
	prepTimeMinutes int
	itemNote        string
	modifiers       []preparedModifier
}

type Service struct {
	txm       *database.TxManager
	menuRepo  *menu.Repository
	tableRepo *table.Repository
	storeRepo *store.Repository
	auditRec  *audit.Recorder
	broker    *realtime.Broker
}

func NewService(
	txm *database.TxManager,
	menuRepo *menu.Repository,
	tableRepo *table.Repository,
	storeRepo *store.Repository,
	auditRec *audit.Recorder,
) *Service {
	return &Service{
		txm:       txm,
		menuRepo:  menuRepo,
		tableRepo: tableRepo,
		storeRepo: storeRepo,
		auditRec:  auditRec,
	}
}

func (s *Service) CreateCustomerOrder(ctx context.Context, req CreateCustomerOrderRequest, idempotencyKey string, corrID string) (OrderView, int, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		return OrderView{}, 0, httpserver.NewAppError(http.StatusBadRequest, "MISSING_IDEMPOTENCY_KEY", "Header Idempotency-Key wajib disertakan.")
	}

	reqBytes, _ := json.Marshal(req)
	reqHashSum := sha256.Sum256(reqBytes)
	reqHash := hex.EncodeToString(reqHashSum[:])

	var result OrderView
	statusCode := http.StatusCreated

	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		// 1. Check idempotency store atomically
		var existingHash string
		var existingStatus int
		var existingBody []byte
		err := tx.QueryRow(ctx, `
			SELECT request_hash, response_status, response_body
			FROM idempotency_keys
			WHERE scope = 'customer_order_create' AND key = $1
			FOR UPDATE
		`, idempotencyKey).Scan(&existingHash, &existingStatus, &existingBody)
		if err == nil {
			if existingHash != reqHash {
				return httpserver.NewAppError(http.StatusConflict, "IDEMPOTENCY_CONFLICT", "Idempotency-Key sudah digunakan untuk payload berbeda.")
			}
			if err := json.Unmarshal(existingBody, &result); err != nil {
				return err
			}
			statusCode = existingStatus
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		// 2. Load authoritative store_settings
		settings, err := s.storeRepo.Get(ctx, tx)
		if err != nil {
			return err
		}

		// Pattern 2 Guard A: Only accept QR orders when Cashier Shift is OPEN (if enabled by Owner)
		if settings.RequireOpenShiftForQR {
			var shiftOpen bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cashier_shifts WHERE status = 'OPEN')`).Scan(&shiftOpen); err != nil {
				return err
			}
			if !shiftOpen {
				return httpserver.NewAppError(http.StatusConflict, "STORE_CLOSED", "Outlet sedang tutup. Pesanan belum dapat diproses saat ini.")
			}
		}

		// Determine initial status early (Pattern 2: No Lock Before Paid)
		initialStatus := "NEW"
		var expiresAt time.Time
		if req.PaymentMethod == "QRIS" {
			expiresAt = time.Now().UTC().Add(time.Duration(settings.QRISExpiryMinutes) * time.Minute)
			if settings.RequirePaymentBeforeKitchenQRIS {
				initialStatus = "WAITING_PAYMENT"
			}
		} else {
			expiresAt = time.Now().UTC().Add(time.Duration(settings.CashExpiryMinutes) * time.Minute)
			if settings.RequirePaymentBeforeKitchenCash {
				initialStatus = "WAITING_PAYMENT"
			}
		}

		// 3. Resolve QR token & table (Pattern 2: do NOT lock table as OCCUPIED while WAITING_PAYMENT)
		var tableID *uuid.UUID
		var tableSessionID *uuid.UUID
		var tableCode, tableName string

		if req.OrderType == "DINE_IN" && strings.TrimSpace(req.QRToken) == "" {
			return httpserver.NewAppError(http.StatusBadRequest, "QR_TOKEN_REQUIRED", "Pesanan makan di tempat memerlukan QR meja yang valid.")
		}

		if strings.TrimSpace(req.QRToken) != "" {
			tb, err := s.tableRepo.ResolveQRToken(ctx, tx, security.HashToken(req.QRToken))
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return httpserver.NewAppError(http.StatusNotFound, "INVALID_QR_TOKEN", "QR meja tidak valid atau sudah dinonaktifkan. Silakan hubungi kasir.")
				}
				return err
			}
			if req.OrderType == "DINE_IN" {
				if tb.Status == "MAINTENANCE" {
					return httpserver.NewAppError(http.StatusConflict, "TABLE_UNAVAILABLE", "Meja sedang tidak dapat digunakan. Silakan hubungi kasir.")
				}
				// Pattern 2 Guard B: Dynamic max pending WAITING_PAYMENT orders per table (Owner configurable)
				if initialStatus == "WAITING_PAYMENT" && settings.MaxPendingOrdersPerTable > 0 {
					var pendingCount int
					if err := tx.QueryRow(ctx, `
						SELECT COUNT(*) FROM orders
						WHERE table_id = $1
						  AND status = 'WAITING_PAYMENT'
						  AND payment_status = 'UNPAID'
						  AND (expires_at IS NULL OR expires_at > NOW())
					`, tb.ID).Scan(&pendingCount); err != nil {
						return err
					}
					if pendingCount >= settings.MaxPendingOrdersPerTable {
						return httpserver.NewAppError(
							http.StatusTooManyRequests,
							"TOO_MANY_PENDING_ORDERS",
							fmt.Sprintf("Meja ini sudah mencapai batas %d pesanan menunggu pembayaran. Selesaikan pembayaran terlebih dahulu atau hubungi kasir.", settings.MaxPendingOrdersPerTable),
						)
					}
				}

				tableID = &tb.ID
				tableCode = tb.Code
				tableName = tb.Name
				// Only open/occupy table session immediately if order goes straight to kitchen (NEW)
				if initialStatus != "WAITING_PAYMENT" {
					sessID, err := s.tableRepo.GetOrCreateActiveSession(ctx, tx, tb.ID, "CUSTOMER_QR")
					if err != nil {
						return err
					}
					tableSessionID = &sessID
				}
			}
		}

		// 4. Load authoritative menu catalog & validate every item + modifier rules
		catalog, err := s.menuRepo.GetPublicCatalog(ctx, tx)
		if err != nil {
			return err
		}
		menuMap := make(map[uuid.UUID]menu.MenuItem, len(catalog.Menus))
		for _, m := range catalog.Menus {
			menuMap[m.ID] = m
		}

		preparedItems := make([]preparedItem, 0, len(req.Items))
		subtotal := 0.0

		for _, in := range req.Items {
			m, ok := menuMap[in.MenuID]
			if !ok {
				return httpserver.NewAppError(http.StatusBadRequest, "MENU_NOT_FOUND", "Salah satu menu tidak ditemukan atau sudah dinonaktifkan.")
			}
			if !m.IsAvailable {
				return httpserver.NewAppError(http.StatusConflict, "MENU_UNAVAILABLE", fmt.Sprintf("Menu '%s' sedang habis. Silakan perbarui keranjang Anda.", m.Name))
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
							return httpserver.NewAppError(http.StatusConflict, "MODIFIER_UNAVAILABLE", fmt.Sprintf("Pilihan '%s' pada '%s' sedang tidak tersedia.", opt.Name, m.Name))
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
					return httpserver.NewAppError(http.StatusBadRequest, "MODIFIER_REQUIRED", fmt.Sprintf("Pilihan '%s' wajib dipilih minimal %d untuk %s.", grp.Name, grp.MinSelect, m.Name))
				}
				if groupCount > grp.MaxSelect {
					return httpserver.NewAppError(http.StatusBadRequest, "MODIFIER_LIMIT_EXCEEDED", fmt.Sprintf("Pilihan '%s' maksimal %d untuk %s.", grp.Name, grp.MaxSelect, m.Name))
				}
			}

			if matchedSelected != len(selectedSet) {
				return httpserver.NewAppError(http.StatusBadRequest, "INVALID_MODIFIER", fmt.Sprintf("Terdapat modifier yang tidak valid untuk menu '%s'.", m.Name))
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

		// 5. Server-side authoritative pricing calculation
		pricing := CalculateOrderTotals(subtotal, 0, req.OrderType, settings)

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
				idempotency_key, expires_at
			) VALUES (
				$1, $2, $3, 'CUSTOMER_QR',
				$4, $5, $6, $7,
				$8, 'UNPAID', $9,
				$10, $11,
				$12, $13,
				$14, $15,
				$16, $17,
				$18, $19
			)
			RETURNING id, created_at
		`,
			orderNumber, orderTokenHash, req.OrderType,
			tableID, tableSessionID, strings.TrimSpace(req.CustomerName), strings.TrimSpace(req.CustomerNote),
			initialStatus, req.PaymentMethod,
			pricing.SubtotalAmount, pricing.DiscountAmount,
			pricing.TaxRatePercent, pricing.TaxAmount,
			pricing.ServiceChargePercent, pricing.ServiceChargeAmount,
			pricing.PackagingFeeAmount, pricing.TotalAmount,
			idempotencyKey, expiresAt,
		).Scan(&orderID, &createdAt)
		if err != nil {
			return err
		}

		itemViews := make([]OrderItemView, 0, len(preparedItems))
		for _, pi := range preparedItems {
			var itemID uuid.UUID
			err := tx.QueryRow(ctx, `
				INSERT INTO order_items (
					order_id, menu_id, menu_name_snapshot, base_price_snapshot,
					quantity, modifiers_total_snapshot, line_subtotal,
					discount_amount, tax_amount, final_amount,
					item_note, status, prep_time_minutes_snapshot
				) VALUES (
					$1, $2, $3, $4,
					$5, $6, $7,
					0, 0, $7,
					$8, 'NEW', $9
				)
				RETURNING id
			`,
				orderID, pi.menuID, pi.menuName, pi.basePrice,
				pi.quantity, pi.modifiersTotal, pi.lineSubtotal,
				pi.itemNote, pi.prepTimeMinutes,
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

			// Pattern 2 (No Lock Before Paid): only reserve stock immediately if order skips WAITING_PAYMENT
			if initialStatus != "WAITING_PAYMENT" {
				modOptIDs := make([]uuid.UUID, 0, len(pi.modifiers))
				for _, pm := range pi.modifiers {
					modOptIDs = append(modOptIDs, pm.optionID)
				}
				if err := inventory.ReserveForOrderItemTx(ctx, tx, orderID, itemID, pi.menuID, pi.quantity, modOptIDs, settings.AllowNegativeStock); err != nil {
					return err
				}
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

		// 7. Record order status log
		if err := s.auditRec.RecordOrderStatus(ctx, tx, audit.OrderStatusLog{
			OrderID:       orderID,
			OldStatus:     "",
			NewStatus:     initialStatus,
			ActorType:     "CUSTOMER",
			Source:        "CUSTOMER_QR",
			CorrelationID: corrID,
		}); err != nil {
			return err
		}

		result = OrderView{
			ID:                   orderID,
			OrderNumber:          orderNumber,
			OrderToken:           rawOrderToken,
			OrderType:            req.OrderType,
			Source:               "CUSTOMER_QR",
			TableCode:            tableCode,
			TableName:            tableName,
			TableSessionID:       tableSessionID,
			CustomerName:         strings.TrimSpace(req.CustomerName),
			CustomerNote:         strings.TrimSpace(req.CustomerNote),
			Status:               initialStatus,
			PaymentStatus:        "UNPAID",
			PaymentMethod:        req.PaymentMethod,
			SubtotalAmount:       pricing.SubtotalAmount,
			DiscountAmount:       pricing.DiscountAmount,
			TaxRatePercent:       pricing.TaxRatePercent,
			TaxAmount:            pricing.TaxAmount,
			ServiceChargePercent: pricing.ServiceChargePercent,
			ServiceChargeAmount:  pricing.ServiceChargeAmount,
			PackagingFeeAmount:   pricing.PackagingFeeAmount,
			TotalAmount:          pricing.TotalAmount,
			ExpiresAt:            &expiresAt,
			CreatedAt:            createdAt,
			Items:                itemViews,
		}

		respBytes, err := json.Marshal(result)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO idempotency_keys (scope, key, request_hash, response_status, response_body, expires_at)
			VALUES ('customer_order_create', $1, $2, $3, $4, NOW() + INTERVAL '24 hours')
		`, idempotencyKey, reqHash, statusCode, respBytes)
		return err
	})

	if err == nil && s.broker != nil {
		s.broker.Publish("order.created", result.ID.String())
		if result.TableCode != "" {
			s.broker.Publish("table.updated", result.TableCode)
		}
	}

	return result, statusCode, err
}

func (s *Service) TrackByOrderToken(ctx context.Context, rawOrderToken string) (OrderView, error) {
	tokenHash := security.HashToken(rawOrderToken)
	pool := s.txm.Pool()

	var o OrderView
	err := pool.QueryRow(ctx, `
		SELECT
			o.id, o.order_number, o.order_type, o.source,
			COALESCE(t.code, ''), COALESCE(t.name, ''), o.table_session_id,
			o.customer_name, o.customer_note, o.status, o.payment_status, o.payment_method,
			o.subtotal_amount::float8, o.discount_amount::float8,
			o.tax_rate_percent::float8, o.tax_amount::float8,
			o.service_charge_percent::float8, o.service_charge_amount::float8,
			o.packaging_fee_amount::float8, o.total_amount::float8,
			o.expires_at, o.created_at
		FROM orders o
		LEFT JOIN tables t ON t.id = o.table_id
		WHERE o.order_token_hash = $1
	`, tokenHash).Scan(
		&o.ID, &o.OrderNumber, &o.OrderType, &o.Source,
		&o.TableCode, &o.TableName, &o.TableSessionID,
		&o.CustomerName, &o.CustomerNote, &o.Status, &o.PaymentStatus, &o.PaymentMethod,
		&o.SubtotalAmount, &o.DiscountAmount,
		&o.TaxRatePercent, &o.TaxAmount,
		&o.ServiceChargePercent, &o.ServiceChargeAmount,
		&o.PackagingFeeAmount, &o.TotalAmount,
		&o.ExpiresAt, &o.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderView{}, httpserver.NewAppError(http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan atau tautan sudah tidak berlaku.")
		}
		return OrderView{}, err
	}

	items, err := s.loadOrderItems(ctx, pool, o.ID)
	if err != nil {
		return OrderView{}, err
	}
	o.Items = items
	return o, nil
}

type OrderListFilter struct {
	FromDate       string // YYYY-MM-DD (outlet timezone Asia/Jakarta)
	ToDate         string // YYYY-MM-DD (inclusive)
	StatusGroup    string // ALL | UNPAID | ACTIVE_KITCHEN | READY | DONE
	TableSessionID string // Optional UUID filter for active table session
	Page           int
	Limit          int
}

type PaginatedOrdersResponse struct {
	Items      []OrderView `json:"items"`
	Page       int         `json:"page"`
	Limit      int         `json:"limit"`
	Total      int         `json:"total"`
	TotalPages int         `json:"total_pages"`
}

func (s *Service) ListOrdersPaginated(ctx context.Context, f OrderListFilter) (PaginatedOrdersResponse, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit <= 0 || f.Limit > 50 {
		f.Limit = 8
	}

	where := []string{"1=1"}
	args := make([]any, 0, 6)
	argIdx := 1

	if f.FromDate != "" {
		where = append(where, fmt.Sprintf("(o.created_at AT TIME ZONE 'Asia/Jakarta')::date >= $%d::date", argIdx))
		args = append(args, f.FromDate)
		argIdx++
	}
	if f.ToDate != "" {
		where = append(where, fmt.Sprintf("(o.created_at AT TIME ZONE 'Asia/Jakarta')::date <= $%d::date", argIdx))
		args = append(args, f.ToDate)
		argIdx++
	}
	if f.TableSessionID != "" {
		if sid, err := uuid.Parse(f.TableSessionID); err == nil {
			where = append(where, fmt.Sprintf("o.table_session_id = $%d", argIdx))
			args = append(args, sid)
			argIdx++
		}
	}

	switch strings.ToUpper(f.StatusGroup) {
	case "UNPAID":
		where = append(where, "o.payment_status != 'PAID' AND o.status != 'CANCELLED'")
	case "ACTIVE_KITCHEN":
		where = append(where, "o.status IN ('NEW', 'COOKING')")
	case "READY":
		where = append(where, "o.status = 'READY'")
	case "DONE":
		where = append(where, "o.status IN ('SERVED', 'CANCELLED')")
	}

	whereSQL := strings.Join(where, " AND ")
	pool := s.txm.Pool()

	var total int
	countSQL := "SELECT COUNT(*) FROM orders o WHERE " + whereSQL
	if err := pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return PaginatedOrdersResponse{}, err
	}

	offset := (f.Page - 1) * f.Limit
	listSQL := fmt.Sprintf(`
		SELECT
			o.id, o.order_number, o.order_type, o.source,
			COALESCE(t.code, ''), COALESCE(t.name, ''), o.table_session_id,
			o.customer_name, o.customer_note, o.status, o.payment_status, o.payment_method,
			o.subtotal_amount::float8, o.discount_amount::float8,
			o.tax_rate_percent::float8, o.tax_amount::float8,
			o.service_charge_percent::float8, o.service_charge_amount::float8,
			o.packaging_fee_amount::float8, o.total_amount::float8,
			o.expires_at, o.created_at
		FROM orders o
		LEFT JOIN tables t ON t.id = o.table_id
		WHERE %s
		ORDER BY o.created_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, argIdx, argIdx+1)

	listArgs := append(append([]any{}, args...), f.Limit, offset)
	rows, err := pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return PaginatedOrdersResponse{}, err
	}
	defer rows.Close()

	orders := make([]OrderView, 0)
	for rows.Next() {
		var o OrderView
		if err := rows.Scan(
			&o.ID, &o.OrderNumber, &o.OrderType, &o.Source,
			&o.TableCode, &o.TableName, &o.TableSessionID,
			&o.CustomerName, &o.CustomerNote, &o.Status, &o.PaymentStatus, &o.PaymentMethod,
			&o.SubtotalAmount, &o.DiscountAmount,
			&o.TaxRatePercent, &o.TaxAmount,
			&o.ServiceChargePercent, &o.ServiceChargeAmount,
			&o.PackagingFeeAmount, &o.TotalAmount,
			&o.ExpiresAt, &o.CreatedAt,
		); err != nil {
			return PaginatedOrdersResponse{}, err
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return PaginatedOrdersResponse{}, err
	}

	for i := range orders {
		items, err := s.loadOrderItems(ctx, pool, orders[i].ID)
		if err != nil {
			return PaginatedOrdersResponse{}, err
		}
		orders[i].Items = items
	}

	totalPages := (total + f.Limit - 1) / f.Limit
	if totalPages < 1 {
		totalPages = 1
	}

	return PaginatedOrdersResponse{
		Items:      orders,
		Page:       f.Page,
		Limit:      f.Limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

func (s *Service) loadOrderItems(ctx context.Context, db database.DBTX, orderID uuid.UUID) ([]OrderItemView, error) {
	rows, err := db.Query(ctx, `
		SELECT id, menu_id, menu_name_snapshot, base_price_snapshot::float8,
		       quantity, modifiers_total_snapshot::float8, line_subtotal::float8,
		       final_amount::float8, item_note, status, prep_time_minutes_snapshot
		FROM order_items
		WHERE order_id = $1
		ORDER BY created_at
	`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]OrderItemView, 0)
	itemIdx := make(map[uuid.UUID]int)
	for rows.Next() {
		var it OrderItemView
		if err := rows.Scan(
			&it.ID, &it.MenuID, &it.MenuName, &it.BasePrice,
			&it.Quantity, &it.ModifiersTotal, &it.LineSubtotal,
			&it.FinalAmount, &it.ItemNote, &it.Status, &it.PrepTimeMinutes,
		); err != nil {
			return nil, err
		}
		it.Modifiers = make([]OrderItemModifierView, 0)
		itemIdx[it.ID] = len(items)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	modRows, err := db.Query(ctx, `
		SELECT m.id, m.order_item_id, m.group_name_snapshot, m.option_name_snapshot, m.price_delta_snapshot::float8
		FROM order_items_modifiers m
		JOIN order_items oi ON oi.id = m.order_item_id
		WHERE oi.order_id = $1
		ORDER BY m.created_at
	`, orderID)
	if err != nil {
		return nil, err
	}
	defer modRows.Close()

	for modRows.Next() {
		var mv OrderItemModifierView
		var itemID uuid.UUID
		if err := modRows.Scan(&mv.ID, &itemID, &mv.GroupName, &mv.OptionName, &mv.PriceDelta); err != nil {
			return nil, err
		}
		if idx, ok := itemIdx[itemID]; ok {
			items[idx].Modifiers = append(items[idx].Modifiers, mv)
		}
	}
	return items, modRows.Err()
}

func generateOrderNumber() string {
	now := time.Now()
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 4)
	for i := range buf {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			buf[i] = 'X'
		} else {
			buf[i] = chars[n.Int64()]
		}
	}
	return fmt.Sprintf("WK-%s-%s", now.Format("060102"), string(buf))
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) CreateCustomerOrder(w http.ResponseWriter, r *http.Request) {
	var req CreateCustomerOrderRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}

	idemKey := r.Header.Get("Idempotency-Key")
	order, status, err := h.svc.CreateCustomerOrder(r.Context(), req, idemKey, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, status, order)
}

func (h *Handler) TrackOrder(w http.ResponseWriter, r *http.Request) {
	rawToken := chi.URLParam(r, "orderToken")
	order, err := h.svc.TrackByOrderToken(r.Context(), rawToken)
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, order)
}

func (h *Handler) ListStaffOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	dateParam := strings.TrimSpace(q.Get("date"))
	fromDate := strings.TrimSpace(q.Get("from"))
	toDate := strings.TrimSpace(q.Get("to"))
	if dateParam != "" {
		fromDate = dateParam
		toDate = dateParam
	}

	res, err := h.svc.ListOrdersPaginated(r.Context(), OrderListFilter{
		FromDate:       fromDate,
		ToDate:         toDate,
		StatusGroup:    strings.TrimSpace(q.Get("status_group")),
		TableSessionID: strings.TrimSpace(q.Get("table_session_id")),
		Page:           page,
		Limit:          limit,
	})
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, res)
}
