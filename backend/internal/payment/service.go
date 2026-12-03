package payment

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/audit"
	"warkoporder/internal/auth"
	"warkoporder/internal/inventory"
	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
	"warkoporder/internal/platform/realtime"
	"warkoporder/internal/platform/security"
	"warkoporder/internal/store"
	"warkoporder/internal/table"
)

type AttemptView struct {
	ID                uuid.UUID  `json:"id"`
	OrderID           uuid.UUID  `json:"order_id"`
	OrderNumber       string     `json:"order_number,omitempty"`
	MerchantOrderID   string     `json:"merchant_order_id"`
	Provider          string     `json:"provider"`
	PaymentMethodCode string     `json:"payment_method_code"`
	RequestedAmount   float64    `json:"requested_amount"`
	ProviderReference string     `json:"provider_reference"`
	QRString          string     `json:"qr_string"`
	PaymentURL        string     `json:"payment_url"`
	Status            string     `json:"status"`
	IsLatePaid        bool       `json:"is_late_paid"`
	ReviewNote        string     `json:"review_note"`
	ExpiresAt         time.Time  `json:"expires_at"`
	CreatedAt         time.Time  `json:"created_at"`
}

type RefundView struct {
	ID            uuid.UUID  `json:"id"`
	OrderID       uuid.UUID  `json:"order_id"`
	OrderNumber   string     `json:"order_number,omitempty"`
	RefundNumber  string     `json:"refund_number"`
	Method        string     `json:"method"`
	Amount        float64    `json:"amount"`
	Reason        string     `json:"reason"`
	Status        string     `json:"status"`
	RequestedBy   *uuid.UUID `json:"requested_by,omitempty"`
	ApprovedBy    *uuid.UUID `json:"approved_by,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"`
}

type OrderPaymentSummary struct {
	OrderID         uuid.UUID     `json:"order_id"`
	OrderNumber     string        `json:"order_number"`
	OrderStatus     string        `json:"order_status"`
	PaymentStatus   string        `json:"payment_status"`
	TotalAmount     float64       `json:"total_amount"`
	PaidAmount      float64       `json:"paid_amount"`
	RemainingAmount float64       `json:"remaining_amount"`
	DuitkuEnv       string        `json:"duitku_env"`
	MockMode        bool          `json:"mock_mode"`
	CallbackURL     string        `json:"callback_url,omitempty"`
	Attempts        []AttemptView `json:"attempts"`
	Refunds         []RefundView  `json:"refunds"`
}

type DuitkuCallbackPayload struct {
	MerchantCode    string `json:"merchantCode"`
	Amount          string `json:"amount"`
	MerchantOrderID string `json:"merchantOrderId"`
	ProductDetail   string `json:"productDetail"`
	PaymentCode     string `json:"paymentCode"`
	ResultCode      string `json:"resultCode"`
	MerchantUserID  string `json:"merchantUserId"`
	Reference       string `json:"reference"`
	Signature       string `json:"signature"`
}

type CallbackResult struct {
	Status  string `json:"status"`
	Message string `json:"message"`
}

// DerivePaymentStatus computes authoritative order payment_status from total and allocated sum (AC-11).
func DerivePaymentStatus(totalAmount, allocatedSum float64) string {
	if allocatedSum <= 0 {
		return "UNPAID"
	}
	if allocatedSum+0.01 >= totalAmount {
		return "PAID"
	}
	return "PARTIALLY_PAID"
}

type Service struct {
	txm       *database.TxManager
	storeRepo *store.Repository
	auditRec  *audit.Recorder
	broker    *realtime.Broker
	duitku    *DuitkuClient
}

func NewService(
	txm *database.TxManager,
	storeRepo *store.Repository,
	auditRec *audit.Recorder,
	broker *realtime.Broker,
	duitku *DuitkuClient,
) *Service {
	return &Service{
		txm:       txm,
		storeRepo: storeRepo,
		auditRec:  auditRec,
		broker:    broker,
		duitku:    duitku,
	}
}

func (s *Service) CreateQRISAttemptByOrderToken(ctx context.Context, rawOrderToken string) (AttemptView, error) {
	tokenHash := security.HashToken(rawOrderToken)
	var orderID uuid.UUID
	err := s.txm.Pool().QueryRow(ctx, `SELECT id FROM orders WHERE order_token_hash = $1`, tokenHash).Scan(&orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AttemptView{}, httpserver.NewAppError(http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan.")
		}
		return AttemptView{}, err
	}
	return s.CreateQRISAttempt(ctx, orderID, 0, "")
}

func (s *Service) CreateQRISAttempt(ctx context.Context, orderID uuid.UUID, requestedAmount float64, returnURL string) (AttemptView, error) {
	pool := s.txm.Pool()

	var orderNumber, orderStatus, paymentStatus, customerName string
	var totalAmount, paidAmount float64
	err := pool.QueryRow(ctx, `
		SELECT
			o.order_number, o.status, o.payment_status, o.customer_name, o.total_amount::float8,
			COALESCE((SELECT SUM(allocated_amount)::float8 FROM payment_allocations WHERE order_id = o.id), 0)
		FROM orders o
		WHERE o.id = $1
	`, orderID).Scan(&orderNumber, &orderStatus, &paymentStatus, &customerName, &totalAmount, &paidAmount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AttemptView{}, httpserver.NewAppError(http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan.")
		}
		return AttemptView{}, err
	}
	if orderStatus == "CANCELLED" {
		return AttemptView{}, httpserver.NewAppError(http.StatusConflict, "ORDER_CANCELLED", "Pesanan sudah dibatalkan.")
	}
	if paymentStatus == "PAID" {
		return AttemptView{}, httpserver.NewAppError(http.StatusConflict, "ALREADY_PAID", "Pesanan sudah lunas.")
	}
	if paymentStatus == "REQUIRES_REVIEW" {
		return AttemptView{}, httpserver.NewAppError(http.StatusConflict, "PAYMENT_UNDER_REVIEW", "Pembayaran pesanan ini sedang ditinjau oleh kasir. Jangan melakukan pembayaran ulang — silakan hubungi kasir.")
	}
	if paymentStatus == "EXPIRED" || paymentStatus == "REFUNDED" || paymentStatus == "PARTIALLY_REFUNDED" {
		return AttemptView{}, httpserver.NewAppError(http.StatusConflict, "PAYMENT_CLOSED", "Status pembayaran pesanan ini sudah tidak menerima QRIS baru.")
	}

	remaining := math.Round((totalAmount-paidAmount)*100) / 100
	if remaining <= 0 {
		return AttemptView{}, httpserver.NewAppError(http.StatusConflict, "ALREADY_PAID", "Sisa tagihan sudah 0.")
	}
	amount := remaining
	if requestedAmount > 0 {
		if requestedAmount > remaining+0.01 {
			return AttemptView{}, httpserver.NewAppError(http.StatusBadRequest, "EXCEEDS_REMAINING", "Nominal melebihi sisa tagihan.")
		}
		amount = math.Round(requestedAmount)
	}

	// Reuse active non-expired PENDING attempt with the same amount to avoid spamming provider
	var existing AttemptView
	err = pool.QueryRow(ctx, `
		SELECT id, order_id, merchant_order_id, provider, payment_method_code,
		       requested_amount::float8, COALESCE(provider_reference, ''), qr_string,
		       payment_url, status, is_late_paid, review_note, expires_at, created_at
		FROM payment_attempts
		WHERE order_id = $1
		  AND status = 'PENDING'
		  AND requested_amount = $2
		  AND expires_at > NOW() + INTERVAL '30 seconds'
		ORDER BY created_at DESC
		LIMIT 1
	`, orderID, amount).Scan(
		&existing.ID, &existing.OrderID, &existing.MerchantOrderID, &existing.Provider, &existing.PaymentMethodCode,
		&existing.RequestedAmount, &existing.ProviderReference, &existing.QRString,
		&existing.PaymentURL, &existing.Status, &existing.IsLatePaid, &existing.ReviewNote, &existing.ExpiresAt, &existing.CreatedAt,
	)
	if err == nil {
		existing.OrderNumber = orderNumber
		return existing, nil
	}

	settings, err := s.storeRepo.Get(ctx, pool)
	if err != nil {
		return AttemptView{}, err
	}
	expiryMins := settings.QRISExpiryMinutes
	if expiryMins <= 0 {
		expiryMins = 10
	}

	merchantOrderID := fmt.Sprintf("%s-%s", orderNumber, randomSuffix(4))
	duitkuResp, err := s.duitku.CreateQRIS(ctx, DuitkuCreateRequest{
		MerchantOrderID: merchantOrderID,
		Amount:          int64(math.Round(amount)),
		ProductDetails:  fmt.Sprintf("Pesanan %s (%s)", orderNumber, settings.OutletName),
		CustomerName:    customerName,
		ExpiryMinutes:   expiryMins,
		ReturnURL:       returnURL,
	})
	if err != nil {
		return AttemptView{}, httpserver.NewAppError(http.StatusBadGateway, "DUITKU_ERROR", "Gagal membuat QRIS ke Duitku: "+err.Error())
	}

	expiresAt := time.Now().UTC().Add(time.Duration(expiryMins) * time.Minute)
	var created AttemptView
	err = pool.QueryRow(ctx, `
		INSERT INTO payment_attempts (
			order_id, merchant_order_id, provider, payment_method_code,
			requested_amount, provider_reference, qr_string, payment_url,
			status, expires_at, raw_request, raw_response
		) VALUES (
			$1, $2, 'DUITKU_QRIS', $3,
			$4, $5, $6, $7,
			'PENDING', $8, $9, $10
		)
		RETURNING id, order_id, merchant_order_id, provider, payment_method_code,
		          requested_amount::float8, COALESCE(provider_reference, ''), qr_string,
		          payment_url, status, is_late_paid, review_note, expires_at, created_at
	`,
		orderID, merchantOrderID, s.duitku.MethodCode(),
		amount, duitkuResp.Reference, duitkuResp.QRString, duitkuResp.PaymentURL,
		expiresAt, duitkuResp.RawRequest, duitkuResp.RawBody,
	).Scan(
		&created.ID, &created.OrderID, &created.MerchantOrderID, &created.Provider, &created.PaymentMethodCode,
		&created.RequestedAmount, &created.ProviderReference, &created.QRString,
		&created.PaymentURL, &created.Status, &created.IsLatePaid, &created.ReviewNote, &created.ExpiresAt, &created.CreatedAt,
	)
	if err != nil {
		return AttemptView{}, err
	}
	created.OrderNumber = orderNumber
	return created, nil
}

func (s *Service) GetOrderPaymentSummaryByToken(ctx context.Context, rawOrderToken string) (OrderPaymentSummary, error) {
	tokenHash := security.HashToken(rawOrderToken)
	var orderID uuid.UUID
	err := s.txm.Pool().QueryRow(ctx, `SELECT id FROM orders WHERE order_token_hash = $1`, tokenHash).Scan(&orderID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderPaymentSummary{}, httpserver.NewAppError(http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan.")
		}
		return OrderPaymentSummary{}, err
	}
	return s.GetOrderPaymentSummary(ctx, orderID, false)
}

func (s *Service) GetOrderPaymentSummary(ctx context.Context, orderID uuid.UUID, includeStaffMeta bool) (OrderPaymentSummary, error) {
	pool := s.txm.Pool()

	var sum OrderPaymentSummary
	err := pool.QueryRow(ctx, `
		SELECT
			o.id, o.order_number, o.status, o.payment_status, o.total_amount::float8,
			COALESCE((SELECT SUM(allocated_amount)::float8 FROM payment_allocations WHERE order_id = o.id), 0)
		FROM orders o
		WHERE o.id = $1
	`, orderID).Scan(&sum.OrderID, &sum.OrderNumber, &sum.OrderStatus, &sum.PaymentStatus, &sum.TotalAmount, &sum.PaidAmount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return OrderPaymentSummary{}, httpserver.NewAppError(http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan.")
		}
		return OrderPaymentSummary{}, err
	}
	sum.RemainingAmount = math.Max(0, math.Round((sum.TotalAmount-sum.PaidAmount)*100)/100)
	sum.DuitkuEnv = s.duitku.Env()
	sum.MockMode = s.duitku.IsMockMode()
	if includeStaffMeta {
		sum.CallbackURL = s.duitku.CallbackURL()
	}

	// Expire any stale PENDING attempts cleanly on read
	_, _ = pool.Exec(ctx, `
		UPDATE payment_attempts
		SET status = 'EXPIRED', updated_at = NOW()
		WHERE order_id = $1 AND status = 'PENDING' AND expires_at <= NOW()
	`, orderID)

	attRows, err := pool.Query(ctx, `
		SELECT id, order_id, merchant_order_id, provider, payment_method_code,
		       requested_amount::float8, COALESCE(provider_reference, ''), qr_string,
		       payment_url, status, is_late_paid, review_note, expires_at, created_at
		FROM payment_attempts
		WHERE order_id = $1
		ORDER BY created_at DESC
	`, orderID)
	if err != nil {
		return OrderPaymentSummary{}, err
	}
	defer attRows.Close()

	sum.Attempts = make([]AttemptView, 0)
	for attRows.Next() {
		var a AttemptView
		if err := attRows.Scan(
			&a.ID, &a.OrderID, &a.MerchantOrderID, &a.Provider, &a.PaymentMethodCode,
			&a.RequestedAmount, &a.ProviderReference, &a.QRString,
			&a.PaymentURL, &a.Status, &a.IsLatePaid, &a.ReviewNote, &a.ExpiresAt, &a.CreatedAt,
		); err != nil {
			return OrderPaymentSummary{}, err
		}
		a.OrderNumber = sum.OrderNumber
		sum.Attempts = append(sum.Attempts, a)
	}

	refRows, err := pool.Query(ctx, `
		SELECT id, order_id, refund_number, method, amount::float8, reason, status,
		       requested_by, approved_by, created_at, completed_at
		FROM refunds
		WHERE order_id = $1
		ORDER BY created_at DESC
	`, orderID)
	if err != nil {
		return OrderPaymentSummary{}, err
	}
	defer refRows.Close()

	sum.Refunds = make([]RefundView, 0)
	for refRows.Next() {
		var r RefundView
		if err := refRows.Scan(
			&r.ID, &r.OrderID, &r.RefundNumber, &r.Method, &r.Amount, &r.Reason, &r.Status,
			&r.RequestedBy, &r.ApprovedBy, &r.CreatedAt, &r.CompletedAt,
		); err != nil {
			return OrderPaymentSummary{}, err
		}
		r.OrderNumber = sum.OrderNumber
		sum.Refunds = append(sum.Refunds, r)
	}

	return sum, nil
}

// HandleDuitkuCallback processes Duitku webhooks idempotently inside an ACID DB transaction (AC-08, AC-09, AC-10).
func (s *Service) HandleDuitkuCallback(ctx context.Context, cb DuitkuCallbackPayload, corrID string) (CallbackResult, error) {
	rawPayload, _ := json.Marshal(cb)
	reportedAmount, _ := strconv.ParseFloat(strings.TrimSpace(cb.Amount), 64)
	sigValid := s.duitku.VerifyCallbackSignature(cb.MerchantCode, cb.Amount, cb.MerchantOrderID, cb.Signature)

	eventKey := fmt.Sprintf("DUITKU:%s:%s:%s", cb.MerchantOrderID, cb.Reference, cb.ResultCode)
	if !sigValid {
		// Log invalid signature attempt with unique suffix so it's always audited
		_, _ = s.txm.Pool().Exec(ctx, `
			INSERT INTO payment_webhook_logs (
				provider, event_key, merchant_order_id, provider_reference, result_code,
				reported_amount, signature_valid, processing_status, note, raw_payload
			) VALUES ('DUITKU', $1, $2, $3, $4, $5, FALSE, 'INVALID_SIGNATURE', 'Signature mismatch', $6)
			ON CONFLICT (event_key) DO NOTHING
		`, eventKey+":INVALID:"+uuid.NewString(), cb.MerchantOrderID, cb.Reference, cb.ResultCode, reportedAmount, rawPayload)
		return CallbackResult{}, httpserver.NewAppError(http.StatusUnauthorized, "INVALID_SIGNATURE", "Signature callback Duitku tidak valid.")
	}

	var result CallbackResult
	var publishedOrderID uuid.UUID

	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		// 1. Idempotency check on event_key (AC-09)
		var alreadyExists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM payment_webhook_logs WHERE event_key = $1)`, eventKey).Scan(&alreadyExists); err != nil {
			return err
		}
		if alreadyExists {
			result = CallbackResult{Status: "DUPLICATE", Message: "Webhook sudah pernah diproses sebelumnya (idempotent)."}
			return nil
		}

		// 2. Lock payment_attempt & order
		var attemptID, orderID uuid.UUID
		var reqAmount float64
		var attStatus string
		var expiresAt time.Time
		err := tx.QueryRow(ctx, `
			SELECT id, order_id, requested_amount::float8, status, expires_at
			FROM payment_attempts
			WHERE merchant_order_id = $1
			FOR UPDATE
		`, cb.MerchantOrderID).Scan(&attemptID, &orderID, &reqAmount, &attStatus, &expiresAt)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				_, _ = tx.Exec(ctx, `
					INSERT INTO payment_webhook_logs (
						provider, event_key, merchant_order_id, provider_reference, result_code,
						reported_amount, signature_valid, processing_status, note, raw_payload
					) VALUES ('DUITKU', $1, $2, $3, $4, $5, TRUE, 'ERROR', 'Merchant order ID not found', $6)
				`, eventKey, cb.MerchantOrderID, cb.Reference, cb.ResultCode, reportedAmount, rawPayload)
				return httpserver.NewAppError(http.StatusNotFound, "ATTEMPT_NOT_FOUND", "Payment attempt tidak ditemukan.")
			}
			return err
		}
		publishedOrderID = orderID

		var orderStatus, orderPayStatus, orderType string
		var tableID, tableSessionID *uuid.UUID
		var orderTotal float64
		err = tx.QueryRow(ctx, `
			SELECT status, payment_status, order_type, table_id, table_session_id, total_amount::float8
			FROM orders
			WHERE id = $1
			FOR UPDATE
		`, orderID).Scan(&orderStatus, &orderPayStatus, &orderType, &tableID, &tableSessionID, &orderTotal)
		if err != nil {
			return err
		}

		// Non-success Duitku result code (e.g. "01" failed/cancelled)
		if cb.ResultCode != "00" {
			_, _ = tx.Exec(ctx, `
				UPDATE payment_attempts
				SET status = CASE WHEN status = 'PENDING' THEN 'FAILED' ELSE status END,
				    callback_received_at = NOW(), updated_at = NOW()
				WHERE id = $1
			`, attemptID)
			_, err = tx.Exec(ctx, `
				INSERT INTO payment_webhook_logs (
					provider, event_key, merchant_order_id, provider_reference, result_code,
					reported_amount, signature_valid, processing_status, note, raw_payload
				) VALUES ('DUITKU', $1, $2, $3, $4, $5, TRUE, 'PROCESSED', 'Non-success resultCode', $6)
			`, eventKey, cb.MerchantOrderID, cb.Reference, cb.ResultCode, reportedAmount, rawPayload)
			result = CallbackResult{Status: "FAILED_RECORDED", Message: "Status gagal dari provider dicatat."}
			return err
		}

		// 3. Amount mismatch guard (Section 17)
		if math.Abs(reportedAmount-reqAmount) > 0.01 {
			note := fmt.Sprintf("Nominal callback (%.0f) tidak cocok dengan tagihan attempt (%.0f).", reportedAmount, reqAmount)
			_, _ = tx.Exec(ctx, `
				UPDATE payment_attempts
				SET status = 'REVIEW_REQUIRED', review_note = $1, callback_received_at = NOW(), updated_at = NOW()
				WHERE id = $2
			`, note, attemptID)
			_, _ = tx.Exec(ctx, `
				UPDATE orders SET payment_status = 'REQUIRES_REVIEW', updated_at = NOW() WHERE id = $1
			`, orderID)
			_, err = tx.Exec(ctx, `
				INSERT INTO payment_webhook_logs (
					provider, event_key, merchant_order_id, provider_reference, result_code,
					reported_amount, signature_valid, processing_status, note, raw_payload
				) VALUES ('DUITKU', $1, $2, $3, $4, $5, TRUE, 'AMOUNT_MISMATCH', $6, $7)
			`, eventKey, cb.MerchantOrderID, cb.Reference, cb.ResultCode, reportedAmount, note, rawPayload)
			result = CallbackResult{Status: "AMOUNT_MISMATCH", Message: note}
			return err
		}

		// 4. Late Payment guard (AC-10: do NOT reactivate cancelled/expired order automatically!)
		isLate := orderStatus == "CANCELLED" || attStatus == "EXPIRED" || time.Now().UTC().After(expiresAt)
		if isLate {
			note := "Pembayaran QRIS diterima setelah batas waktu atau order dibatalkan. Memerlukan keputusan Kasir/Owner."
			_, _ = tx.Exec(ctx, `
				UPDATE payment_attempts
				SET status = 'REVIEW_REQUIRED', is_late_paid = TRUE, review_note = $1,
				    provider_paid_at = NOW(), callback_received_at = NOW(), updated_at = NOW()
				WHERE id = $2
			`, note, attemptID)
			_, _ = tx.Exec(ctx, `
				UPDATE orders SET payment_status = 'REQUIRES_REVIEW', updated_at = NOW() WHERE id = $1
			`, orderID)

			payNum := "PAY-LATE-" + randomSuffix(6)
			_, _ = tx.Exec(ctx, `
				INSERT INTO payments (
					payment_number, method, amount, received_amount, change_amount,
					status, provider_reference, note, confirmed_at
				) VALUES ($1, 'QRIS', $2, $2, 0, 'REQUIRES_REVIEW', $3, $4, NOW())
				ON CONFLICT (provider_reference) DO NOTHING
			`, payNum, reportedAmount, cb.Reference, note)

			_, err = tx.Exec(ctx, `
				INSERT INTO payment_webhook_logs (
					provider, event_key, merchant_order_id, provider_reference, result_code,
					reported_amount, signature_valid, processing_status, note, raw_payload
				) VALUES ('DUITKU', $1, $2, $3, $4, $5, TRUE, 'LATE_PAID', $6, $7)
			`, eventKey, cb.MerchantOrderID, cb.Reference, cb.ResultCode, reportedAmount, note, rawPayload)
			result = CallbackResult{Status: "LATE_PAID", Message: note}
			return err
		}

		// 5. Normal Success: record payment, allocation, and derive PAID / PARTIALLY_PAID
		payNum := "PAY-QR-" + randomSuffix(6)
		var paymentID uuid.UUID
		err = tx.QueryRow(ctx, `
			INSERT INTO payments (
				payment_number, method, amount, received_amount, change_amount,
				status, provider_reference, note, confirmed_at
			) VALUES ($1, 'QRIS', $2, $2, 0, 'SUCCESS', $3, 'Duitku QRIS callback', NOW())
			RETURNING id
		`, payNum, reportedAmount, cb.Reference).Scan(&paymentID)
		if err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO payment_allocations (payment_id, order_id, allocated_amount)
			VALUES ($1, $2, $3)
		`, paymentID, orderID, reportedAmount); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE payment_attempts
			SET status = 'SUCCESS', provider_paid_at = NOW(), callback_received_at = NOW(), updated_at = NOW()
			WHERE id = $1
		`, attemptID); err != nil {
			return err
		}

		var allocatedSum float64
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(SUM(allocated_amount)::float8, 0)
			FROM payment_allocations
			WHERE order_id = $1
		`, orderID).Scan(&allocatedSum); err != nil {
			return err
		}

		newPayStatus := DerivePaymentStatus(orderTotal, allocatedSum)
		newOrderStatus := orderStatus
		if newPayStatus == "PAID" && orderStatus == "WAITING_PAYMENT" {
			newOrderStatus = "NEW"
			// Pattern 2: Occupy table session & reserve stock now that QRIS is PAID
			if orderType == "DINE_IN" && tableID != nil && tableSessionID == nil {
				if sessID, sessErr := table.NewRepository().GetOrCreateActiveSession(ctx, tx, *tableID, "CUSTOMER_QR"); sessErr == nil {
					tableSessionID = &sessID
				}
			}
			// Always allow stock deduction on already-paid QRIS webhook so paid money is never lost
			_ = inventory.ReserveOrderItemsByOrderTx(ctx, tx, orderID, true)
			_, _ = tx.Exec(ctx, `
				UPDATE order_items
				SET accepted_at = COALESCE(accepted_at, NOW()), updated_at = NOW()
				WHERE order_id = $1 AND status = 'NEW'
			`, orderID)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE orders
			SET payment_status = $1, status = $2, table_session_id = COALESCE($3, table_session_id), updated_at = NOW()
			WHERE id = $4
		`, newPayStatus, newOrderStatus, tableSessionID, orderID); err != nil {
			return err
		}

		if newOrderStatus != orderStatus {
			_ = s.auditRec.RecordOrderStatus(ctx, tx, audit.OrderStatusLog{
				OrderID:       orderID,
				OldStatus:     orderStatus,
				NewStatus:     newOrderStatus,
				ActorType:     "PROVIDER",
				Reason:        "Pembayaran QRIS terkonfirmasi",
				Source:        "DUITKU_WEBHOOK",
				CorrelationID: corrID,
			})
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO payment_webhook_logs (
				provider, event_key, merchant_order_id, provider_reference, result_code,
				reported_amount, signature_valid, processing_status, note, raw_payload
			) VALUES ('DUITKU', $1, $2, $3, $4, $5, TRUE, 'PROCESSED', 'Payment allocated', $6)
		`, eventKey, cb.MerchantOrderID, cb.Reference, cb.ResultCode, reportedAmount, rawPayload)
		result = CallbackResult{Status: "PROCESSED", Message: "Pembayaran QRIS berhasil dikonfirmasi."}
		return err
	})

	if err == nil && s.broker != nil && publishedOrderID != uuid.Nil {
		s.broker.Publish("payment.confirmed", publishedOrderID.String())
		s.broker.Publish("order.updated", publishedOrderID.String())
	}
	return result, err
}

func (s *Service) SimulateSandboxCallback(ctx context.Context, attemptID uuid.UUID, scenario string, corrID string) (CallbackResult, error) {
	if s.duitku.Env() != "sandbox" {
		return CallbackResult{}, httpserver.NewAppError(http.StatusForbidden, "SANDBOX_ONLY", "Simulator hanya tersedia di mode sandbox.")
	}

	pool := s.txm.Pool()
	var merchantOrderID, providerRef string
	var reqAmount float64
	err := pool.QueryRow(ctx, `
		SELECT merchant_order_id, COALESCE(provider_reference, ''), requested_amount::float8
		FROM payment_attempts
		WHERE id = $1
	`, attemptID).Scan(&merchantOrderID, &providerRef, &reqAmount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CallbackResult{}, httpserver.NewAppError(http.StatusNotFound, "ATTEMPT_NOT_FOUND", "Payment attempt tidak ditemukan.")
		}
		return CallbackResult{}, err
	}

	amountToReport := int64(math.Round(reqAmount))
	switch scenario {
	case "AMOUNT_MISMATCH":
		amountToReport = amountToReport - 1000
		if amountToReport <= 0 {
			amountToReport = 1000
		}
	case "LATE_PAID":
		// Force attempt expiry into the past so real late-payment guard triggers
		_, _ = pool.Exec(ctx, `UPDATE payment_attempts SET expires_at = NOW() - INTERVAL '2 minutes' WHERE id = $1`, attemptID)
	}

	amountStr := strconv.FormatInt(amountToReport, 10)
	mCode, sig := s.duitku.ComputeSandboxTestSignature(amountStr, merchantOrderID)

	cb := DuitkuCallbackPayload{
		MerchantCode:    mCode,
		Amount:          amountStr,
		MerchantOrderID: merchantOrderID,
		PaymentCode:     s.duitku.MethodCode(),
		ResultCode:      "00",
		Reference:       providerRef,
		Signature:       sig,
	}
	return s.HandleDuitkuCallback(ctx, cb, corrID)
}

func (s *Service) ReconcileAttempt(ctx context.Context, attemptID uuid.UUID, corrID string) (CallbackResult, error) {
	pool := s.txm.Pool()
	var merchantOrderID, providerRef, status string
	var reqAmount float64
	var expiresAt time.Time
	err := pool.QueryRow(ctx, `
		SELECT merchant_order_id, COALESCE(provider_reference, ''), status, requested_amount::float8, expires_at
		FROM payment_attempts
		WHERE id = $1
	`, attemptID).Scan(&merchantOrderID, &providerRef, &status, &reqAmount, &expiresAt)
	if err != nil {
		return CallbackResult{}, httpserver.NewAppError(http.StatusNotFound, "ATTEMPT_NOT_FOUND", "Payment attempt tidak ditemukan.")
	}
	if status == "SUCCESS" {
		return CallbackResult{Status: "ALREADY_SUCCESS", Message: "Pembayaran sudah terkonfirmasi."}, nil
	}

	stResp, err := s.duitku.CheckStatus(ctx, merchantOrderID)
	if err != nil {
		return CallbackResult{}, httpserver.NewAppError(http.StatusBadGateway, "RECONCILE_FAILED", "Gagal memeriksa status ke Duitku: "+err.Error())
	}

	if stResp.StatusCode == "00" {
		amountStr := stResp.Amount
		if amountStr == "" {
			amountStr = strconv.FormatInt(int64(math.Round(reqAmount)), 10)
		}
		mCode, sig := s.duitku.ComputeSandboxTestSignature(amountStr, merchantOrderID)
		return s.HandleDuitkuCallback(ctx, DuitkuCallbackPayload{
			MerchantCode:    mCode,
			Amount:          amountStr,
			MerchantOrderID: merchantOrderID,
			ResultCode:      "00",
			Reference:       firstNonEmpty(stResp.Reference, providerRef),
			Signature:       sig,
		}, corrID)
	}

	if stResp.StatusCode == "02" || time.Now().UTC().After(expiresAt) {
		_, _ = pool.Exec(ctx, `UPDATE payment_attempts SET status = 'EXPIRED', updated_at = NOW() WHERE id = $1 AND status = 'PENDING'`, attemptID)
		return CallbackResult{Status: "EXPIRED", Message: "QRIS sudah kedaluwarsa. Silakan buat QRIS baru."}, nil
	}

	return CallbackResult{Status: "PENDING", Message: "Pembayaran masih menunggu di Duitku."}, nil
}

func (s *Service) ListReviewQueue(ctx context.Context) ([]AttemptView, error) {
	rows, err := s.txm.Pool().Query(ctx, `
		SELECT a.id, a.order_id, o.order_number, a.merchant_order_id, a.provider, a.payment_method_code,
		       a.requested_amount::float8, COALESCE(a.provider_reference, ''), a.qr_string,
		       a.payment_url, a.status, a.is_late_paid, a.review_note, a.expires_at, a.created_at
		FROM payment_attempts a
		JOIN orders o ON o.id = a.order_id
		WHERE a.status = 'REVIEW_REQUIRED'
		ORDER BY a.updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]AttemptView, 0)
	for rows.Next() {
		var a AttemptView
		if err := rows.Scan(
			&a.ID, &a.OrderID, &a.OrderNumber, &a.MerchantOrderID, &a.Provider, &a.PaymentMethodCode,
			&a.RequestedAmount, &a.ProviderReference, &a.QRString,
			&a.PaymentURL, &a.Status, &a.IsLatePaid, &a.ReviewNote, &a.ExpiresAt, &a.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) ResolveReview(ctx context.Context, attemptID uuid.UUID, decision, note string, actor auth.Principal, corrID string) error {
	var orderID uuid.UUID
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var reqAmount float64
		var providerRef, attStatus string
		err := tx.QueryRow(ctx, `
			SELECT order_id, requested_amount::float8, COALESCE(provider_reference, ''), status
			FROM payment_attempts
			WHERE id = $1
			FOR UPDATE
		`, attemptID).Scan(&orderID, &reqAmount, &providerRef, &attStatus)
		if err != nil {
			return httpserver.NewAppError(http.StatusNotFound, "ATTEMPT_NOT_FOUND", "Payment attempt tidak ditemukan.")
		}
		if attStatus != "REVIEW_REQUIRED" {
			return httpserver.NewAppError(http.StatusConflict, "NOT_IN_REVIEW", "Payment attempt ini tidak sedang dalam status review.")
		}

		var orderStatus string
		var orderTotal float64
		if err := tx.QueryRow(ctx, `SELECT status, total_amount::float8 FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&orderStatus, &orderTotal); err != nil {
			return err
		}

		if decision == "ACCEPT_FULFILL" {
			if orderStatus == "CANCELLED" {
				return httpserver.NewAppError(http.StatusConflict, "ORDER_CANCELLED", "Order sudah dibatalkan — pilih Tandai Refund atau buat order baru.")
			}

			var paymentID uuid.UUID
			err := tx.QueryRow(ctx, `
				UPDATE payments SET status = 'SUCCESS', confirmed_by = $1, note = $2
				WHERE provider_reference = $3
				RETURNING id
			`, actor.UserID, note, providerRef).Scan(&paymentID)
			if errors.Is(err, pgx.ErrNoRows) {
				payNum := "PAY-REV-" + randomSuffix(6)
				err = tx.QueryRow(ctx, `
					INSERT INTO payments (
						payment_number, method, amount, received_amount, change_amount,
						status, provider_reference, note, confirmed_by, confirmed_at
					) VALUES ($1, 'QRIS', $2, $2, 0, 'SUCCESS', $3, $4, $5, NOW())
					RETURNING id
				`, payNum, reqAmount, firstNonEmpty(providerRef, "REV-"+attemptID.String()), note, actor.UserID).Scan(&paymentID)
			}
			if err != nil {
				return err
			}

			_, err = tx.Exec(ctx, `
				INSERT INTO payment_allocations (payment_id, order_id, allocated_amount)
				VALUES ($1, $2, $3)
			`, paymentID, orderID, reqAmount)
			if err != nil {
				return err
			}

			var allocatedSum float64
			_ = tx.QueryRow(ctx, `SELECT COALESCE(SUM(allocated_amount)::float8, 0) FROM payment_allocations WHERE order_id = $1`, orderID).Scan(&allocatedSum)
			newPayStatus := DerivePaymentStatus(orderTotal, allocatedSum)
			newOrderStatus := orderStatus
			if newPayStatus == "PAID" && orderStatus == "WAITING_PAYMENT" {
				newOrderStatus = "NEW"
			}

			_, _ = tx.Exec(ctx, `UPDATE orders SET payment_status = $1, status = $2, updated_at = NOW() WHERE id = $3`, newPayStatus, newOrderStatus, orderID)
			_, _ = tx.Exec(ctx, `UPDATE payment_attempts SET status = 'SUCCESS', review_note = $1, updated_at = NOW() WHERE id = $2`, "Resolved ACCEPT_FULFILL: "+note, attemptID)
		} else {
			// MARK_FOR_REFUND
			refNum := "RF-" + randomSuffix(6)
			_, err := tx.Exec(ctx, `
				INSERT INTO refunds (order_id, refund_number, method, amount, reason, status, requested_by)
				VALUES ($1, $2, 'QRIS', $3, $4, 'PENDING_APPROVAL', $5)
			`, orderID, refNum, reqAmount, "Review resolution: "+note, actor.UserID)
			if err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `UPDATE payment_attempts SET status = 'FAILED', review_note = $1, updated_at = NOW() WHERE id = $2`, "Resolved MARK_FOR_REFUND: "+note, attemptID)
		}

		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "payment.resolve_review",
			EntityType:    "payment_attempt",
			EntityID:      attemptID.String(),
			Reason:        note,
			Source:        "CASHIER_POS",
			NewValue:      map[string]string{"decision": decision},
			CorrelationID: corrID,
		})
	})

	if err == nil && s.broker != nil {
		s.broker.Publish("payment.confirmed", orderID.String())
		s.broker.Publish("order.updated", orderID.String())
	}
	return err
}

func (s *Service) ListRefunds(ctx context.Context) ([]RefundView, error) {
	rows, err := s.txm.Pool().Query(ctx, `
		SELECT r.id, r.order_id, o.order_number, r.refund_number, r.method, r.amount::float8,
		       r.reason, r.status, r.requested_by, r.approved_by, r.created_at, r.completed_at
		FROM refunds r
		JOIN orders o ON o.id = r.order_id
		ORDER BY r.created_at DESC
		LIMIT 50
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RefundView, 0)
	for rows.Next() {
		var r RefundView
		if err := rows.Scan(
			&r.ID, &r.OrderID, &r.OrderNumber, &r.RefundNumber, &r.Method, &r.Amount,
			&r.Reason, &r.Status, &r.RequestedBy, &r.ApprovedBy, &r.CreatedAt, &r.CompletedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) RequestRefund(ctx context.Context, orderID uuid.UUID, method string, amount float64, reason string, actor auth.Principal, corrID string) (RefundView, error) {
	var created RefundView
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		settings, err := s.storeRepo.Get(ctx, tx)
		if err != nil {
			return err
		}

		var orderNumber string
		var paidAmount float64
		err = tx.QueryRow(ctx, `
			SELECT o.order_number,
			       COALESCE((SELECT SUM(allocated_amount)::float8 FROM payment_allocations WHERE order_id = o.id), 0)
			FROM orders o
			WHERE o.id = $1
			FOR UPDATE
		`, orderID).Scan(&orderNumber, &paidAmount)
		if err != nil {
			return httpserver.NewAppError(http.StatusNotFound, "ORDER_NOT_FOUND", "Pesanan tidak ditemukan.")
		}
		if amount > paidAmount+0.01 {
			return httpserver.NewAppError(http.StatusBadRequest, "REFUND_EXCEEDS_PAID", "Nominal refund melebihi dana yang sudah terbayar.")
		}

		status := "PENDING_APPROVAL"
		var approvedBy *uuid.UUID
		var approvedAt, completedAt *time.Time
		now := time.Now().UTC()
		if actor.RoleCode == "OWNER" || actor.RoleCode == "DEVELOPER" || amount <= settings.RefundApprovalThreshold {
			approvedBy = &actor.UserID
			approvedAt = &now
			if method == "CASH" {
				status = "COMPLETED"
				completedAt = &now
			} else {
				status = "PROCESSING"
			}
		}

		refNum := "RF-" + randomSuffix(6)
		err = tx.QueryRow(ctx, `
			INSERT INTO refunds (
				order_id, refund_number, method, amount, reason, status,
				requested_by, approved_by, approved_at, completed_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING id, order_id, refund_number, method, amount::float8, reason, status,
			          requested_by, approved_by, created_at, completed_at
		`, orderID, refNum, method, amount, strings.TrimSpace(reason), status,
			actor.UserID, approvedBy, approvedAt, completedAt).Scan(
			&created.ID, &created.OrderID, &created.RefundNumber, &created.Method, &created.Amount,
			&created.Reason, &created.Status, &created.RequestedBy, &created.ApprovedBy, &created.CreatedAt, &created.CompletedAt,
		)
		if err != nil {
			return err
		}
		created.OrderNumber = orderNumber

		if status == "COMPLETED" {
			newPayStatus := "PARTIALLY_REFUNDED"
			if amount+0.01 >= paidAmount {
				newPayStatus = "REFUNDED"
			}
			_, _ = tx.Exec(ctx, `UPDATE orders SET payment_status = $1, updated_at = NOW() WHERE id = $2`, newPayStatus, orderID)
		}

		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "payment.refund_request",
			EntityType:    "refund",
			EntityID:      created.ID.String(),
			Reason:        strings.TrimSpace(reason),
			Source:        "CASHIER_POS",
			NewValue:      created,
			CorrelationID: corrID,
		})
	})
	if err == nil && s.broker != nil {
		s.broker.Publish("order.updated", orderID.String())
	}
	return created, err
}

func (s *Service) ApproveRefund(ctx context.Context, refundID uuid.UUID, approve bool, actor auth.Principal, corrID string) error {
	if actor.RoleCode != "OWNER" && actor.RoleCode != "DEVELOPER" {
		return httpserver.NewAppError(http.StatusForbidden, "OWNER_ONLY", "Persetujuan refund hanya dapat dilakukan oleh Owner.")
	}
	var orderID uuid.UUID
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var oldStatus string
		var amount float64
		err := tx.QueryRow(ctx, `
			SELECT order_id, status, amount::float8 FROM refunds WHERE id = $1 FOR UPDATE
		`, refundID).Scan(&orderID, &oldStatus, &amount)
		if err != nil {
			return httpserver.NewAppError(http.StatusNotFound, "REFUND_NOT_FOUND", "Data refund tidak ditemukan.")
		}
		if oldStatus != "PENDING_APPROVAL" && oldStatus != "PROCESSING" {
			return httpserver.NewAppError(http.StatusConflict, "INVALID_REFUND_STATUS", "Status refund sudah final.")
		}

		newStatus := "REJECTED"
		if approve {
			newStatus = "COMPLETED"
		}
		_, err = tx.Exec(ctx, `
			UPDATE refunds
			SET status = $1, approved_by = $2, approved_at = COALESCE(approved_at, NOW()),
			    completed_at = CASE WHEN $1 = 'COMPLETED' THEN NOW() ELSE completed_at END,
			    updated_at = NOW()
			WHERE id = $3
		`, newStatus, actor.UserID, refundID)
		if err != nil {
			return err
		}

		if newStatus == "COMPLETED" {
			var paidAmount, refundedAmount float64
			_ = tx.QueryRow(ctx, `SELECT COALESCE(SUM(allocated_amount)::float8, 0) FROM payment_allocations WHERE order_id = $1`, orderID).Scan(&paidAmount)
			_ = tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount)::float8, 0) FROM refunds WHERE order_id = $1 AND status = 'COMPLETED'`, orderID).Scan(&refundedAmount)
			paySt := "PARTIALLY_REFUNDED"
			if refundedAmount+0.01 >= paidAmount {
				paySt = "REFUNDED"
			}
			_, _ = tx.Exec(ctx, `UPDATE orders SET payment_status = $1, updated_at = NOW() WHERE id = $2`, paySt, orderID)
		}

		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "payment.refund_approve",
			EntityType:    "refund",
			EntityID:      refundID.String(),
			Source:        "OWNER_APPROVAL",
			OldValue:      map[string]string{"status": oldStatus},
			NewValue:      map[string]string{"status": newStatus},
			CorrelationID: corrID,
		})
	})
	if err == nil && s.broker != nil {
		s.broker.Publish("order.updated", orderID.String())
	}
	return err
}

// StartExpiryWorker periodically expires overdue QRIS payment attempts and
// auto-cancels unpaid WAITING_PAYMENT QRIS orders once their 10-minute window passes.
// Cash orders are intentionally NOT auto-cancelled aggressively (Section 9.2).
func (s *Service) StartExpiryWorker(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.ExpireOverdueQRISOrders(ctx)
		}
	}
}

func (s *Service) ExpireOverdueQRISOrders(ctx context.Context) error {
	pool := s.txm.Pool()

	// 1. Mark overdue PENDING QRIS attempts as EXPIRED
	_, _ = pool.Exec(ctx, `
		UPDATE payment_attempts
		SET status = 'EXPIRED', updated_at = NOW()
		WHERE status = 'PENDING' AND expires_at <= NOW()
	`)

	// 2. Find unpaid WAITING_PAYMENT QRIS orders past expires_at
	rows, err := pool.Query(ctx, `
		SELECT id
		FROM orders
		WHERE payment_method = 'QRIS'
		  AND status = 'WAITING_PAYMENT'
		  AND payment_status = 'UNPAID'
		  AND expires_at IS NOT NULL
		  AND expires_at <= NOW()
		LIMIT 50
	`)
	if err != nil {
		return err
	}
	var overdueIDs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err == nil {
			overdueIDs = append(overdueIDs, id)
		}
	}
	rows.Close()

	for _, orderID := range overdueIDs {
		cancelled := false
		_ = s.txm.WithTx(ctx, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `
				UPDATE orders
				SET status = 'CANCELLED', payment_status = 'EXPIRED', updated_at = NOW()
				WHERE id = $1
				  AND status = 'WAITING_PAYMENT'
				  AND payment_status = 'UNPAID'
			`, orderID)
			if err != nil || tag.RowsAffected() == 0 {
				return err
			}

			_, err = tx.Exec(ctx, `
				UPDATE order_items
				SET status = 'CANCELLED', cancelled_at = NOW(),
				    cancel_reason = 'Batas waktu pembayaran QRIS habis', updated_at = NOW()
				WHERE order_id = $1 AND status != 'CANCELLED'
			`, orderID)
			if err != nil {
				return err
			}

			_ = inventory.ReleaseOrderReservationsTx(ctx, tx, orderID)

			cancelled = true
			return s.auditRec.RecordOrderStatus(ctx, tx, audit.OrderStatusLog{
				OrderID:   orderID,
				OldStatus: "WAITING_PAYMENT",
				NewStatus: "CANCELLED",
				ActorType: "SYSTEM",
				Reason:    "Batas waktu pembayaran QRIS habis (auto-expired)",
				Source:    "EXPIRY_WORKER",
			})
		})

		if cancelled && s.broker != nil {
			s.broker.Publish("order.updated", orderID.String())
		}
	}
	return nil
}

func randomSuffix(n int) string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	for i := range b {
		v, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			b[i] = 'X'
		} else {
			b[i] = chars[v.Int64()]
		}
	}
	return string(b)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
