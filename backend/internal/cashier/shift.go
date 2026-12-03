package cashier

import (
	"context"
	"crypto/rand"
	"errors"
	"math"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/audit"
	"warkoporder/internal/auth"
	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
)

type CashMovementView struct {
	ID           uuid.UUID `json:"id"`
	MovementType string    `json:"movement_type"`
	Amount       float64   `json:"amount"`
	Note         string    `json:"note"`
	CreatedAt    time.Time `json:"created_at"`
}

type ShiftView struct {
	ID                  uuid.UUID          `json:"id"`
	ShiftNumber         string             `json:"shift_number"`
	OpenedByName        string             `json:"opened_by_name"`
	ClosedByName        string             `json:"closed_by_name,omitempty"`
	Status              string             `json:"status"`
	OpeningCash         float64            `json:"opening_cash"`
	CashIn              float64            `json:"cash_in"`
	CashOut             float64            `json:"cash_out"`
	CashSales           float64            `json:"cash_sales"`
	CashRefunds         float64            `json:"cash_refunds"`
	ExpectedCash        float64            `json:"expected_cash"`
	ActualCash          *float64           `json:"actual_cash,omitempty"`
	VarianceAmount      *float64           `json:"variance_amount,omitempty"`
	VarianceNote        string             `json:"variance_note"`
	RequiresOwnerReview bool               `json:"requires_owner_review"`
	OpenedAt            time.Time          `json:"opened_at"`
	ClosedAt            *time.Time         `json:"closed_at,omitempty"`
	Movements           []CashMovementView `json:"movements,omitempty"`
}

type ShiftOverviewResponse struct {
	ActiveShift  *ShiftView  `json:"active_shift"`
	RecentShifts []ShiftView `json:"recent_shifts"`
}

type ExpenseView struct {
	ID                 uuid.UUID `json:"id"`
	Category           string    `json:"category"`
	Description        string    `json:"description"`
	Amount             float64   `json:"amount"`
	PaidFromCashDrawer bool      `json:"paid_from_cash_drawer"`
	RecordedByName     string    `json:"recorded_by_name"`
	ExpenseDate        string    `json:"expense_date"`
	CreatedAt          time.Time `json:"created_at"`
}

type OpenShiftRequest struct {
	OpeningCash float64 `json:"opening_cash" validate:"gte=0"`
	Note        string  `json:"note" validate:"max=200"`
}

type CashMovementRequest struct {
	MovementType string  `json:"movement_type" validate:"required,oneof=CASH_IN CASH_OUT"`
	Amount       float64 `json:"amount" validate:"required,gt=0"`
	Note         string  `json:"note" validate:"required,min=3,max=200"`
}

type CloseShiftRequest struct {
	ActualCash   float64 `json:"actual_cash" validate:"gte=0"`
	VarianceNote string  `json:"variance_note" validate:"max=300"`
}

type CreateExpenseRequest struct {
	Category           string  `json:"category" validate:"required,min=2,max=60"`
	Description        string  `json:"description" validate:"required,min=3,max=250"`
	Amount             float64 `json:"amount" validate:"required,gt=0"`
	PaidFromCashDrawer bool    `json:"paid_from_cash_drawer"`
}

// CalculateExpectedCash implements Section 12.3:
// ExpectedCash = OpeningCash + CashIn - CashOut + CashSales - CashRefunds
func CalculateExpectedCash(opening, cashIn, cashOut, cashSales, cashRefunds float64) float64 {
	return math.Round((opening+cashIn-cashOut+cashSales-cashRefunds)*100) / 100
}

// CalculateVariance implements Section 12.3: Variance = ActualCash - ExpectedCash.
func CalculateVariance(actual, expected float64) float64 {
	return math.Round((actual-expected)*100) / 100
}

type Service struct {
	txm      *database.TxManager
	auditRec *audit.Recorder
}

func NewService(txm *database.TxManager, auditRec *audit.Recorder) *Service {
	return &Service{txm: txm, auditRec: auditRec}
}

func (s *Service) GetOverview(ctx context.Context) (ShiftOverviewResponse, error) {
	pool := s.txm.Pool()
	var resp ShiftOverviewResponse

	var activeID uuid.UUID
	err := pool.QueryRow(ctx, `SELECT id FROM cashier_shifts WHERE status = 'OPEN' LIMIT 1`).Scan(&activeID)
	if err == nil {
		sv, err := s.loadShift(ctx, pool, activeID, true)
		if err != nil {
			return resp, err
		}
		resp.ActiveShift = &sv
	}

	rows, err := pool.Query(ctx, `
		SELECT id FROM cashier_shifts WHERE status = 'CLOSED' ORDER BY closed_at DESC LIMIT 15
	`)
	if err != nil {
		return resp, err
	}
	defer rows.Close()

	resp.RecentShifts = make([]ShiftView, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return resp, err
		}
		sv, err := s.loadShift(ctx, pool, id, false)
		if err != nil {
			return resp, err
		}
		resp.RecentShifts = append(resp.RecentShifts, sv)
	}
	return resp, rows.Err()
}

func (s *Service) loadShift(ctx context.Context, db database.DBTX, shiftID uuid.UUID, withMovements bool) (ShiftView, error) {
	var sv ShiftView
	err := db.QueryRow(ctx, `
		SELECT s.id, s.shift_number, uo.full_name, COALESCE(uc.full_name, ''), s.status,
		       s.opening_cash::float8, s.expected_cash::float8,
		       s.actual_cash::float8, s.variance_amount::float8, s.variance_note,
		       s.requires_owner_review, s.opened_at, s.closed_at
		FROM cashier_shifts s
		JOIN user_profiles uo ON uo.id = s.opened_by
		LEFT JOIN user_profiles uc ON uc.id = s.closed_by
		WHERE s.id = $1
	`, shiftID).Scan(
		&sv.ID, &sv.ShiftNumber, &sv.OpenedByName, &sv.ClosedByName, &sv.Status,
		&sv.OpeningCash, &sv.ExpectedCash, &sv.ActualCash, &sv.VarianceAmount,
		&sv.VarianceNote, &sv.RequiresOwnerReview, &sv.OpenedAt, &sv.ClosedAt,
	)
	if err != nil {
		return sv, err
	}

	mRows, err := db.Query(ctx, `
		SELECT id, movement_type, amount::float8, note, created_at
		FROM cash_movements
		WHERE shift_id = $1
		ORDER BY created_at ASC
	`, shiftID)
	if err != nil {
		return sv, err
	}
	defer mRows.Close()

	var moves []CashMovementView
	for mRows.Next() {
		var m CashMovementView
		if err := mRows.Scan(&m.ID, &m.MovementType, &m.Amount, &m.Note, &m.CreatedAt); err != nil {
			return sv, err
		}
		switch m.MovementType {
		case "CASH_IN":
			sv.CashIn += m.Amount
		case "CASH_OUT":
			sv.CashOut += m.Amount
		case "CASH_SALE":
			sv.CashSales += m.Amount
		case "CASH_REFUND":
			sv.CashRefunds += m.Amount
		}
		if withMovements {
			moves = append(moves, m)
		}
	}

	sv.ExpectedCash = CalculateExpectedCash(sv.OpeningCash, sv.CashIn, sv.CashOut, sv.CashSales, sv.CashRefunds)
	if withMovements {
		if moves == nil {
			moves = make([]CashMovementView, 0)
		}
		sv.Movements = moves
	}
	return sv, mRows.Err()
}

func (s *Service) OpenShift(ctx context.Context, req OpenShiftRequest, actor auth.Principal, corrID string) (ShiftView, error) {
	var created ShiftView
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var hasOpen bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cashier_shifts WHERE status = 'OPEN')`).Scan(&hasOpen); err != nil {
			return err
		}
		if hasOpen {
			return httpserver.NewAppError(http.StatusConflict, "SHIFT_ALREADY_OPEN", "Masih ada shift kasir yang terbuka. Tutup shift sebelumnya terlebih dahulu.")
		}

		shiftNum := "SHF-" + time.Now().Format("060102") + "-" + randomSuffix(3)
		var shiftID uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO cashier_shifts (shift_number, opened_by, status, opening_cash, expected_cash)
			VALUES ($1, $2, 'OPEN', $3, $3)
			RETURNING id
		`, shiftNum, actor.UserID, req.OpeningCash).Scan(&shiftID)
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO cash_movements (shift_id, movement_type, amount, note, created_by)
			VALUES ($1, 'OPENING', $2, $3, $4)
		`, shiftID, req.OpeningCash, strings.TrimSpace(req.Note), actor.UserID)
		if err != nil {
			return err
		}

		if err := s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "cashier.open_shift",
			EntityType:    "cashier_shift",
			EntityID:      shiftID.String(),
			Source:        "CASHIER_SHIFT",
			NewValue:      map[string]any{"shift_number": shiftNum, "opening_cash": req.OpeningCash},
			CorrelationID: corrID,
		}); err != nil {
			return err
		}

		created, err = s.loadShift(ctx, tx, shiftID, true)
		return err
	})
	return created, err
}

func (s *Service) RecordCashMovement(ctx context.Context, req CashMovementRequest, actor auth.Principal, corrID string) (ShiftView, error) {
	var updated ShiftView
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var shiftID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM cashier_shifts WHERE status = 'OPEN' FOR UPDATE`).Scan(&shiftID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpserver.NewAppError(http.StatusConflict, "NO_OPEN_SHIFT", "Belum ada shift kasir yang terbuka. Buka shift terlebih dahulu.")
			}
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO cash_movements (shift_id, movement_type, amount, reference_type, note, created_by)
			VALUES ($1, $2, $3, 'MANUAL', $4, $5)
		`, shiftID, req.MovementType, req.Amount, strings.TrimSpace(req.Note), actor.UserID)
		if err != nil {
			return err
		}

		if err := s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "cashier." + strings.ToLower(req.MovementType),
			EntityType:    "cashier_shift",
			EntityID:      shiftID.String(),
			Reason:        strings.TrimSpace(req.Note),
			Source:        "CASHIER_SHIFT",
			NewValue:      map[string]any{"type": req.MovementType, "amount": req.Amount},
			CorrelationID: corrID,
		}); err != nil {
			return err
		}

		updated, err = s.loadShift(ctx, tx, shiftID, true)
		return err
	})
	return updated, err
}

func (s *Service) CloseShift(ctx context.Context, req CloseShiftRequest, actor auth.Principal, corrID string) (ShiftView, error) {
	var closed ShiftView
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var shiftID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM cashier_shifts WHERE status = 'OPEN' FOR UPDATE`).Scan(&shiftID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpserver.NewAppError(http.StatusConflict, "NO_OPEN_SHIFT", "Tidak ada shift terbuka untuk ditutup.")
			}
			return err
		}

		current, err := s.loadShift(ctx, tx, shiftID, false)
		if err != nil {
			return err
		}

		variance := CalculateVariance(req.ActualCash, current.ExpectedCash)
		if math.Abs(variance) > 0.01 && strings.TrimSpace(req.VarianceNote) == "" {
			return httpserver.NewAppError(http.StatusBadRequest, "VARIANCE_NOTE_REQUIRED", "Terdapat selisih kas. Wajib mengisi catatan alasan selisih.")
		}
		needsReview := math.Abs(variance) >= 10000

		_, err = tx.Exec(ctx, `
			INSERT INTO cash_movements (shift_id, movement_type, amount, note, created_by)
			VALUES ($1, 'CLOSING', $2, $3, $4)
		`, shiftID, req.ActualCash, strings.TrimSpace(req.VarianceNote), actor.UserID)
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `
			UPDATE cashier_shifts
			SET status = 'CLOSED', closed_by = $1, expected_cash = $2, actual_cash = $3,
			    variance_amount = $4, variance_note = $5, requires_owner_review = $6, closed_at = NOW()
			WHERE id = $7
		`, actor.UserID, current.ExpectedCash, req.ActualCash, variance, strings.TrimSpace(req.VarianceNote), needsReview, shiftID)
		if err != nil {
			return err
		}

		if err := s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "cashier.close_shift",
			EntityType:    "cashier_shift",
			EntityID:      shiftID.String(),
			Reason:        strings.TrimSpace(req.VarianceNote),
			Source:        "CASHIER_SHIFT",
			NewValue:      map[string]any{"expected_cash": current.ExpectedCash, "actual_cash": req.ActualCash, "variance": variance},
			CorrelationID: corrID,
		}); err != nil {
			return err
		}

		closed, err = s.loadShift(ctx, tx, shiftID, true)
		return err
	})
	return closed, err
}

func (s *Service) ListExpenses(ctx context.Context) ([]ExpenseView, error) {
	rows, err := s.txm.Pool().Query(ctx, `
		SELECT e.id, e.category, e.description, e.amount::float8, e.paid_from_cash_drawer,
		       u.full_name, TO_CHAR(e.expense_date, 'YYYY-MM-DD'), e.created_at
		FROM expenses e
		JOIN user_profiles u ON u.id = e.recorded_by
		ORDER BY e.created_at DESC
		LIMIT 50
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ExpenseView, 0)
	for rows.Next() {
		var ev ExpenseView
		if err := rows.Scan(&ev.ID, &ev.Category, &ev.Description, &ev.Amount, &ev.PaidFromCashDrawer, &ev.RecordedByName, &ev.ExpenseDate, &ev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *Service) RecordExpense(ctx context.Context, req CreateExpenseRequest, actor auth.Principal, corrID string) (ExpenseView, error) {
	var created ExpenseView
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var openShiftID *uuid.UUID
		var sid uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM cashier_shifts WHERE status = 'OPEN' FOR UPDATE`).Scan(&sid); err == nil {
			openShiftID = &sid
		}

		if req.PaidFromCashDrawer && openShiftID == nil {
			return httpserver.NewAppError(http.StatusConflict, "NO_OPEN_SHIFT", "Pengeluaran dari laci kas memerlukan shift kasir yang terbuka.")
		}

		var expID uuid.UUID
		var expDate string
		var createdAt time.Time
		err := tx.QueryRow(ctx, `
			INSERT INTO expenses (shift_id, category, description, amount, paid_from_cash_drawer, recorded_by)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, TO_CHAR(expense_date, 'YYYY-MM-DD'), created_at
		`, openShiftID, strings.TrimSpace(req.Category), strings.TrimSpace(req.Description), req.Amount, req.PaidFromCashDrawer, actor.UserID).Scan(&expID, &expDate, &createdAt)
		if err != nil {
			return err
		}

		if req.PaidFromCashDrawer && openShiftID != nil {
			_, err = tx.Exec(ctx, `
				INSERT INTO cash_movements (shift_id, movement_type, amount, reference_type, reference_id, note, created_by)
				VALUES ($1, 'CASH_OUT', $2, 'EXPENSE', $3, $4, $5)
			`, *openShiftID, req.Amount, expID.String(), "["+strings.TrimSpace(req.Category)+"] "+strings.TrimSpace(req.Description), actor.UserID)
			if err != nil {
				return err
			}
		}

		created = ExpenseView{
			ID:                 expID,
			Category:           strings.TrimSpace(req.Category),
			Description:        strings.TrimSpace(req.Description),
			Amount:             req.Amount,
			PaidFromCashDrawer: req.PaidFromCashDrawer,
			RecordedByName:     actor.FullName,
			ExpenseDate:        expDate,
			CreatedAt:          createdAt,
		}

		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "expense.create",
			EntityType:    "expense",
			EntityID:      expID.String(),
			Reason:        strings.TrimSpace(req.Description),
			Source:        "CASHIER_SHIFT",
			NewValue:      created,
			CorrelationID: corrID,
		})
	})
	return created, err
}

// RecordCashSaleOnOpenShiftTx credits CASH_SALE on the active open shift (if any) when cash is paid.
func RecordCashSaleOnOpenShiftTx(ctx context.Context, tx pgx.Tx, amount float64, paymentID uuid.UUID, note string, actorID uuid.UUID) {
	var shiftID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM cashier_shifts WHERE status = 'OPEN' LIMIT 1`).Scan(&shiftID); err != nil {
		return
	}
	_, _ = tx.Exec(ctx, `
		INSERT INTO cash_movements (shift_id, movement_type, amount, reference_type, reference_id, note, created_by)
		VALUES ($1, 'CASH_SALE', $2, 'PAYMENT', $3, $4, $5)
	`, shiftID, amount, paymentID.String(), note, actorID)
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetOverview(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.GetOverview(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, resp)
}

func (h *Handler) OpenShift(w http.ResponseWriter, r *http.Request) {
	var req OpenShiftRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	sv, err := h.svc.OpenShift(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, sv)
}

func (h *Handler) RecordCashMovement(w http.ResponseWriter, r *http.Request) {
	var req CashMovementRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	sv, err := h.svc.RecordCashMovement(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, sv)
}

func (h *Handler) CloseShift(w http.ResponseWriter, r *http.Request) {
	var req CloseShiftRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	sv, err := h.svc.CloseShift(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, sv)
}

func (h *Handler) ListExpenses(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListExpenses(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, items)
}

func (h *Handler) RecordExpense(w http.ResponseWriter, r *http.Request) {
	var req CreateExpenseRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	ev, err := h.svc.RecordExpense(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, ev)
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
