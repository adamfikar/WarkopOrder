package store

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/audit"
	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
)

type Settings struct {
	OutletName                      string    `json:"outlet_name"`
	OutletTagline                   string    `json:"outlet_tagline"`
	Address                         string    `json:"address"`
	Phone                           string    `json:"phone"`
	Timezone                        string    `json:"timezone"`
	TaxRatePercent                  float64   `json:"tax_rate_percent"`
	ServiceChargePercent            float64   `json:"service_charge_percent"`
	PackagingFeeAmount              float64   `json:"packaging_fee_amount"`
	RoundingUnit                    int       `json:"rounding_unit"`
	QRISExpiryMinutes               int       `json:"qris_expiry_minutes"`
	CashExpiryMinutes               int       `json:"cash_expiry_minutes"`
	RequirePaymentBeforeKitchenQRIS bool      `json:"require_payment_before_kitchen_qris"`
	RequirePaymentBeforeKitchenCash bool      `json:"require_payment_before_kitchen_cash"`
	RequireOpenShiftForQR           bool      `json:"require_open_shift_for_qr"`
	MaxPendingOrdersPerTable        int       `json:"max_pending_orders_per_table"`
	AllowNegativeStock              bool      `json:"allow_negative_stock"`
	RefundApprovalThreshold         float64   `json:"refund_approval_threshold"`
	OpnameApprovalVarianceThreshold float64   `json:"opname_approval_variance_threshold"`
	UpdatedAt                       time.Time `json:"updated_at"`
}

type UpdateSettingsRequest struct {
	OutletName                      string  `json:"outlet_name" validate:"required,min=2,max=120"`
	OutletTagline                   string  `json:"outlet_tagline" validate:"max=200"`
	Address                         string  `json:"address" validate:"max=300"`
	Phone                           string  `json:"phone" validate:"max=40"`
	Timezone                        string  `json:"timezone" validate:"required,max=64"`
	TaxRatePercent                  float64 `json:"tax_rate_percent" validate:"gte=0,lte=100"`
	ServiceChargePercent            float64 `json:"service_charge_percent" validate:"gte=0,lte=100"`
	PackagingFeeAmount              float64 `json:"packaging_fee_amount" validate:"gte=0"`
	RoundingUnit                    int     `json:"rounding_unit" validate:"oneof=1 50 100 500 1000"`
	QRISExpiryMinutes               int     `json:"qris_expiry_minutes" validate:"gte=1,lte=120"`
	CashExpiryMinutes               int     `json:"cash_expiry_minutes" validate:"gte=1,lte=180"`
	RequirePaymentBeforeKitchenQRIS bool    `json:"require_payment_before_kitchen_qris"`
	RequirePaymentBeforeKitchenCash bool    `json:"require_payment_before_kitchen_cash"`
	RequireOpenShiftForQR           bool    `json:"require_open_shift_for_qr"`
	MaxPendingOrdersPerTable        int     `json:"max_pending_orders_per_table" validate:"gte=0,lte=50"`
	AllowNegativeStock              bool    `json:"allow_negative_stock"`
	RefundApprovalThreshold         float64 `json:"refund_approval_threshold" validate:"gte=0"`
	OpnameApprovalVarianceThreshold float64 `json:"opname_approval_variance_threshold" validate:"gte=0"`
}

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

func (r *Repository) Get(ctx context.Context, db database.DBTX) (Settings, error) {
	var s Settings
	err := db.QueryRow(ctx, `
		SELECT
			outlet_name, outlet_tagline, address, phone, timezone,
			tax_rate_percent::float8, service_charge_percent::float8, packaging_fee_amount::float8,
			rounding_unit, qris_expiry_minutes, cash_expiry_minutes,
			require_payment_before_kitchen_qris, require_payment_before_kitchen_cash,
			require_open_shift_for_qr, max_pending_orders_per_table,
			allow_negative_stock, refund_approval_threshold::float8,
			opname_approval_variance_threshold::float8, updated_at
		FROM store_settings
		WHERE id = 1
	`).Scan(
		&s.OutletName, &s.OutletTagline, &s.Address, &s.Phone, &s.Timezone,
		&s.TaxRatePercent, &s.ServiceChargePercent, &s.PackagingFeeAmount,
		&s.RoundingUnit, &s.QRISExpiryMinutes, &s.CashExpiryMinutes,
		&s.RequirePaymentBeforeKitchenQRIS, &s.RequirePaymentBeforeKitchenCash,
		&s.RequireOpenShiftForQR, &s.MaxPendingOrdersPerTable,
		&s.AllowNegativeStock, &s.RefundApprovalThreshold,
		&s.OpnameApprovalVarianceThreshold, &s.UpdatedAt,
	)
	return s, err
}

func (r *Repository) Update(ctx context.Context, db database.DBTX, req UpdateSettingsRequest, actorID uuid.UUID) (Settings, error) {
	var s Settings
	err := db.QueryRow(ctx, `
		UPDATE store_settings
		SET
			outlet_name = $1,
			outlet_tagline = $2,
			address = $3,
			phone = $4,
			timezone = $5,
			tax_rate_percent = $6,
			service_charge_percent = $7,
			packaging_fee_amount = $8,
			rounding_unit = $9,
			qris_expiry_minutes = $10,
			cash_expiry_minutes = $11,
			require_payment_before_kitchen_qris = $12,
			require_payment_before_kitchen_cash = $13,
			require_open_shift_for_qr = $14,
			max_pending_orders_per_table = $15,
			allow_negative_stock = $16,
			refund_approval_threshold = $17,
			opname_approval_variance_threshold = $18,
			updated_by = $19,
			updated_at = NOW()
		WHERE id = 1
		RETURNING
			outlet_name, outlet_tagline, address, phone, timezone,
			tax_rate_percent::float8, service_charge_percent::float8, packaging_fee_amount::float8,
			rounding_unit, qris_expiry_minutes, cash_expiry_minutes,
			require_payment_before_kitchen_qris, require_payment_before_kitchen_cash,
			require_open_shift_for_qr, max_pending_orders_per_table,
			allow_negative_stock, refund_approval_threshold::float8,
			opname_approval_variance_threshold::float8, updated_at
	`,
		req.OutletName, req.OutletTagline, req.Address, req.Phone, req.Timezone,
		req.TaxRatePercent, req.ServiceChargePercent, req.PackagingFeeAmount,
		req.RoundingUnit, req.QRISExpiryMinutes, req.CashExpiryMinutes,
		req.RequirePaymentBeforeKitchenQRIS, req.RequirePaymentBeforeKitchenCash,
		req.RequireOpenShiftForQR, req.MaxPendingOrdersPerTable,
		req.AllowNegativeStock, req.RefundApprovalThreshold,
		req.OpnameApprovalVarianceThreshold, actorID,
	).Scan(
		&s.OutletName, &s.OutletTagline, &s.Address, &s.Phone, &s.Timezone,
		&s.TaxRatePercent, &s.ServiceChargePercent, &s.PackagingFeeAmount,
		&s.RoundingUnit, &s.QRISExpiryMinutes, &s.CashExpiryMinutes,
		&s.RequirePaymentBeforeKitchenQRIS, &s.RequirePaymentBeforeKitchenCash,
		&s.RequireOpenShiftForQR, &s.MaxPendingOrdersPerTable,
		&s.AllowNegativeStock, &s.RefundApprovalThreshold,
		&s.OpnameApprovalVarianceThreshold, &s.UpdatedAt,
	)
	return s, err
}

type Service struct {
	txm   *database.TxManager
	repo  *Repository
	audit *audit.Recorder
}

func NewService(txm *database.TxManager, repo *Repository, auditRec *audit.Recorder) *Service {
	return &Service{txm: txm, repo: repo, audit: auditRec}
}

func (s *Service) GetSettings(ctx context.Context) (Settings, error) {
	return s.repo.Get(ctx, s.txm.Pool())
}

func (s *Service) UpdateSettings(ctx context.Context, req UpdateSettingsRequest, actorID uuid.UUID, corrID string) (Settings, error) {
	var updated Settings
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		oldVal, err := s.repo.Get(ctx, tx)
		if err != nil {
			return err
		}
		updated, err = s.repo.Update(ctx, tx, req, actorID)
		if err != nil {
			return err
		}
		return s.audit.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actorID,
			Action:        "settings.update",
			EntityType:    "store_settings",
			EntityID:      "1",
			Source:        "ADMIN_UI",
			OldValue:      oldVal,
			NewValue:      updated,
			CorrelationID: corrID,
		})
	})
	return updated, err
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetPublicSettings(w http.ResponseWriter, r *http.Request) {
	s, err := h.svc.GetSettings(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, s)
}
