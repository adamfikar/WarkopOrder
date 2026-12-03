package inventory

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"sort"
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

type StockUnit struct {
	ID               uuid.UUID `json:"id"`
	Code             string    `json:"code"`
	Name             string    `json:"name"`
	BaseUnitCode     string    `json:"base_unit_code"`
	ConversionFactor float64   `json:"conversion_factor"`
}

type IngredientView struct {
	ID           uuid.UUID `json:"id"`
	Code         string    `json:"code"`
	Name         string    `json:"name"`
	BaseUnit     string    `json:"base_unit"`
	OnHandQty    float64   `json:"on_hand_qty"`
	ReservedQty  float64   `json:"reserved_qty"`
	AvailableQty float64   `json:"available_qty"`
	MinStockQty  float64   `json:"min_stock_qty"`
	UnitCost     float64   `json:"unit_cost"`
	IsLowStock   bool      `json:"is_low_stock"`
}

type StockLogView struct {
	ID             uuid.UUID `json:"id"`
	IngredientID   uuid.UUID `json:"ingredient_id"`
	IngredientCode string    `json:"ingredient_code"`
	IngredientName string    `json:"ingredient_name"`
	BaseUnit       string    `json:"base_unit"`
	MovementType   string    `json:"movement_type"`
	QtyDelta       float64   `json:"qty_delta"`
	QtyBefore      float64   `json:"qty_before"`
	QtyAfter       float64   `json:"qty_after"`
	ReferenceType  string    `json:"reference_type"`
	OrderNumber    string    `json:"order_number,omitempty"`
	MenuName       string    `json:"menu_name,omitempty"`
	Reason         string    `json:"reason"`
	CreatedAt      time.Time `json:"created_at"`
}

type RecordMovementRequest struct {
	IngredientID uuid.UUID `json:"ingredient_id" validate:"required"`
	MovementType string    `json:"movement_type" validate:"required,oneof=RESTOCK WASTE ADJUSTMENT"`
	Qty          float64   `json:"qty" validate:"required,ne=0"`
	UnitCode     string    `json:"unit_code" validate:"max=32"`
	UnitCost     float64   `json:"unit_cost" validate:"gte=0"`
	Reason       string    `json:"reason" validate:"required,min=3,max=300"`
}

type OpnameLineInput struct {
	IngredientID uuid.UUID `json:"ingredient_id" validate:"required"`
	PhysicalQty  float64   `json:"physical_qty" validate:"gte=0"`
	Reason       string    `json:"reason" validate:"max=300"`
}

type CreateOpnameRequest struct {
	Note  string            `json:"note" validate:"max=300"`
	Items []OpnameLineInput `json:"items" validate:"required,min=1,dive"`
}

type OpnameDetailView struct {
	ID             uuid.UUID `json:"id"`
	IngredientID   uuid.UUID `json:"ingredient_id"`
	IngredientCode string    `json:"ingredient_code"`
	IngredientName string    `json:"ingredient_name"`
	BaseUnit       string    `json:"base_unit"`
	SystemQty      float64   `json:"system_qty"`
	PhysicalQty    float64   `json:"physical_qty"`
	VarianceQty    float64   `json:"variance_qty"`
	Reason         string    `json:"reason"`
}

type OpnameView struct {
	ID           uuid.UUID          `json:"id"`
	OpnameNumber string             `json:"opname_number"`
	Status       string             `json:"status"`
	Note         string             `json:"note"`
	CreatedAt    time.Time          `json:"created_at"`
	PostedAt     *time.Time         `json:"posted_at,omitempty"`
	Details      []OpnameDetailView `json:"details"`
}

type ApproveOpnameRequest struct {
	Approve bool `json:"approve"`
}

// CalculateAvailable computes Available = OnHand - Reserved (Section 11.3).
func CalculateAvailable(onHand, reserved float64) float64 {
	return math.Round((onHand-reserved)*10000) / 10000
}

// CanReserve checks whether stock satisfies the negative-stock policy (AC-12).
func CanReserve(onHand, reserved, needed float64, allowNegative bool) bool {
	if allowNegative {
		return true
	}
	return CalculateAvailable(onHand, reserved)+1e-6 >= needed
}

type Service struct {
	txm       *database.TxManager
	storeRepo *store.Repository
	auditRec  *audit.Recorder
}

func NewService(txm *database.TxManager, storeRepo *store.Repository, auditRec *audit.Recorder) *Service {
	return &Service{txm: txm, storeRepo: storeRepo, auditRec: auditRec}
}

func (s *Service) ListUnits(ctx context.Context) ([]StockUnit, error) {
	rows, err := s.txm.Pool().Query(ctx, `
		SELECT id, code, name, base_unit_code, conversion_factor::float8
		FROM stock_units
		ORDER BY base_unit_code, conversion_factor
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StockUnit, 0)
	for rows.Next() {
		var u StockUnit
		if err := rows.Scan(&u.ID, &u.Code, &u.Name, &u.BaseUnitCode, &u.ConversionFactor); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Service) ListIngredients(ctx context.Context) ([]IngredientView, error) {
	rows, err := s.txm.Pool().Query(ctx, `
		SELECT id, code, name, base_unit, on_hand_qty::float8, reserved_qty::float8,
		       min_stock_qty::float8, unit_cost::float8
		FROM ingredients
		WHERE is_active = TRUE
		ORDER BY code
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]IngredientView, 0)
	for rows.Next() {
		var ing IngredientView
		if err := rows.Scan(
			&ing.ID, &ing.Code, &ing.Name, &ing.BaseUnit,
			&ing.OnHandQty, &ing.ReservedQty, &ing.MinStockQty, &ing.UnitCost,
		); err != nil {
			return nil, err
		}
		ing.AvailableQty = CalculateAvailable(ing.OnHandQty, ing.ReservedQty)
		ing.IsLowStock = ing.AvailableQty <= ing.MinStockQty
		out = append(out, ing)
	}
	return out, rows.Err()
}

type PaginatedStockLogsResponse struct {
	Items      []StockLogView `json:"items"`
	Page       int            `json:"page"`
	Limit      int            `json:"limit"`
	Total      int            `json:"total"`
	TotalPages int            `json:"total_pages"`
}

func (s *Service) ListStockLogs(ctx context.Context, page, limit int) (PaginatedStockLogsResponse, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 15
	}
	pool := s.txm.Pool()

	var total int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM stock_logs`).Scan(&total); err != nil {
		return PaginatedStockLogsResponse{}, err
	}

	offset := (page - 1) * limit
	rows, err := pool.Query(ctx, `
		SELECT l.id, l.ingredient_id, i.code, i.name, i.base_unit,
		       l.movement_type, l.qty_delta::float8, l.qty_before::float8, l.qty_after::float8,
		       l.reference_type,
		       COALESCE(o.order_number, ''),
		       COALESCE(oi.menu_name_snapshot, ''),
		       l.reason, l.created_at
		FROM stock_logs l
		JOIN ingredients i ON i.id = l.ingredient_id
		LEFT JOIN order_items oi ON l.reference_type = 'ORDER_ITEM' AND l.reference_id = oi.id::text
		LEFT JOIN orders o ON o.id = oi.order_id
		ORDER BY l.created_at DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return PaginatedStockLogsResponse{}, err
	}
	defer rows.Close()

	out := make([]StockLogView, 0)
	for rows.Next() {
		var lv StockLogView
		if err := rows.Scan(
			&lv.ID, &lv.IngredientID, &lv.IngredientCode, &lv.IngredientName, &lv.BaseUnit,
			&lv.MovementType, &lv.QtyDelta, &lv.QtyBefore, &lv.QtyAfter,
			&lv.ReferenceType, &lv.OrderNumber, &lv.MenuName,
			&lv.Reason, &lv.CreatedAt,
		); err != nil {
			return PaginatedStockLogsResponse{}, err
		}
		out = append(out, lv)
	}
	if err := rows.Err(); err != nil {
		return PaginatedStockLogsResponse{}, err
	}

	totalPages := (total + limit - 1) / limit
	if totalPages < 1 {
		totalPages = 1
	}
	return PaginatedStockLogsResponse{
		Items:      out,
		Page:       page,
		Limit:      limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

func (s *Service) RecordMovement(ctx context.Context, req RecordMovementRequest, actor auth.Principal, corrID string) (IngredientView, error) {
	var updated IngredientView
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var code, name, baseUnit string
		var onHand, reserved, minStock, unitCost float64
		err := tx.QueryRow(ctx, `
			SELECT code, name, base_unit, on_hand_qty::float8, reserved_qty::float8, min_stock_qty::float8, unit_cost::float8
			FROM ingredients
			WHERE id = $1 AND is_active = TRUE
			FOR UPDATE
		`, req.IngredientID).Scan(&code, &name, &baseUnit, &onHand, &reserved, &minStock, &unitCost)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return httpserver.NewAppError(http.StatusNotFound, "INGREDIENT_NOT_FOUND", "Bahan baku tidak ditemukan.")
			}
			return err
		}

		factor := 1.0
		if strings.TrimSpace(req.UnitCode) != "" && req.UnitCode != baseUnit {
			var unitBase string
			err := tx.QueryRow(ctx, `
				SELECT base_unit_code, conversion_factor::float8 FROM stock_units WHERE code = $1
			`, req.UnitCode).Scan(&unitBase, &factor)
			if err != nil {
				return httpserver.NewAppError(http.StatusBadRequest, "INVALID_UNIT", "Satuan konversi tidak ditemukan.")
			}
			if unitBase != baseUnit {
				return httpserver.NewAppError(http.StatusBadRequest, "UNIT_MISMATCH", fmt.Sprintf("Satuan '%s' tidak cocok dengan satuan dasar '%s'.", req.UnitCode, baseUnit))
			}
		}

		delta := req.Qty * factor
		if req.MovementType == "RESTOCK" {
			delta = math.Abs(delta)
		} else if req.MovementType == "WASTE" {
			delta = -math.Abs(delta)
		}

		newOnHand := math.Round((onHand+delta)*10000) / 10000
		if newOnHand < 0 {
			settings, _ := s.storeRepo.Get(ctx, tx)
			if !settings.AllowNegativeStock {
				return httpserver.NewAppError(http.StatusConflict, "NEGATIVE_STOCK_FORBIDDEN", "Stok tidak boleh menjadi negatif.")
			}
		}

		newCost := unitCost
		if req.MovementType == "RESTOCK" && req.UnitCost > 0 {
			newCost = req.UnitCost
		}

		_, err = tx.Exec(ctx, `
			UPDATE ingredients
			SET on_hand_qty = $1, unit_cost = $2, updated_by = $3, updated_at = NOW()
			WHERE id = $4
		`, newOnHand, newCost, actor.UserID, req.IngredientID)
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO stock_logs (
				ingredient_id, movement_type, qty_delta, qty_before, qty_after,
				unit_cost, reference_type, reason, created_by
			) VALUES ($1, $2, $3, $4, $5, $6, 'MANUAL', $7, $8)
		`, req.IngredientID, req.MovementType, delta, onHand, newOnHand, newCost, strings.TrimSpace(req.Reason), actor.UserID)
		if err != nil {
			return err
		}

		if err := s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "inventory." + strings.ToLower(req.MovementType),
			EntityType:    "ingredient",
			EntityID:      req.IngredientID.String(),
			Reason:        strings.TrimSpace(req.Reason),
			Source:        "INVENTORY_UI",
			OldValue:      map[string]any{"on_hand_qty": onHand},
			NewValue:      map[string]any{"on_hand_qty": newOnHand, "delta": delta},
			CorrelationID: corrID,
		}); err != nil {
			return err
		}

		updated = IngredientView{
			ID:           req.IngredientID,
			Code:         code,
			Name:         name,
			BaseUnit:     baseUnit,
			OnHandQty:    newOnHand,
			ReservedQty:  reserved,
			AvailableQty: CalculateAvailable(newOnHand, reserved),
			MinStockQty:  minStock,
			UnitCost:     newCost,
			IsLowStock:   CalculateAvailable(newOnHand, reserved) <= minStock,
		}
		return nil
	})
	return updated, err
}

func (s *Service) CreateOpname(ctx context.Context, req CreateOpnameRequest, actor auth.Principal, corrID string) (OpnameView, error) {
	var created OpnameView
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		settings, err := s.storeRepo.Get(ctx, tx)
		if err != nil {
			return err
		}

		opNum := "OPN-" + randomCode(6)
		needsApproval := false

		type preparedLine struct {
			ingID       uuid.UUID
			code        string
			name        string
			baseUnit    string
			systemQty   float64
			physicalQty float64
			varianceQty float64
			reason      string
		}

		lines := make([]preparedLine, 0, len(req.Items))
		for _, item := range req.Items {
			var code, name, baseUnit string
			var sysQty float64
			err := tx.QueryRow(ctx, `
				SELECT code, name, base_unit, on_hand_qty::float8
				FROM ingredients
				WHERE id = $1
				FOR UPDATE
			`, item.IngredientID).Scan(&code, &name, &baseUnit, &sysQty)
			if err != nil {
				return httpserver.NewAppError(http.StatusNotFound, "INGREDIENT_NOT_FOUND", "Bahan baku pada opname tidak ditemukan.")
			}
			variance := math.Round((item.PhysicalQty-sysQty)*10000) / 10000
			if math.Abs(variance) > settings.OpnameApprovalVarianceThreshold && actor.RoleCode != "OWNER" && actor.RoleCode != "DEVELOPER" {
				needsApproval = true
			}
			lines = append(lines, preparedLine{
				ingID:       item.IngredientID,
				code:        code,
				name:        name,
				baseUnit:    baseUnit,
				systemQty:   sysQty,
				physicalQty: item.PhysicalQty,
				varianceQty: variance,
				reason:      strings.TrimSpace(item.Reason),
			})
		}

		status := "POSTED"
		var approvedBy *uuid.UUID
		var approvedAt, postedAt *time.Time
		now := time.Now().UTC()
		if needsApproval {
			status = "PENDING_APPROVAL"
		} else {
			approvedBy = &actor.UserID
			approvedAt = &now
			postedAt = &now
		}

		var opID uuid.UUID
		var createdAt time.Time
		err = tx.QueryRow(ctx, `
			INSERT INTO stock_opnames (opname_number, status, note, created_by, approved_by, approved_at, posted_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, created_at
		`, opNum, status, strings.TrimSpace(req.Note), actor.UserID, approvedBy, approvedAt, postedAt).Scan(&opID, &createdAt)
		if err != nil {
			return err
		}

		detailViews := make([]OpnameDetailView, 0, len(lines))
		for _, ln := range lines {
			var detID uuid.UUID
			err := tx.QueryRow(ctx, `
				INSERT INTO stock_opname_details (opname_id, ingredient_id, system_qty, physical_qty, variance_qty, reason)
				VALUES ($1, $2, $3, $4, $5, $6)
				RETURNING id
			`, opID, ln.ingID, ln.systemQty, ln.physicalQty, ln.varianceQty, ln.reason).Scan(&detID)
			if err != nil {
				return err
			}

			if status == "POSTED" && math.Abs(ln.varianceQty) > 1e-6 {
				_, err = tx.Exec(ctx, `UPDATE ingredients SET on_hand_qty = $1, updated_by = $2, updated_at = NOW() WHERE id = $3`, ln.physicalQty, actor.UserID, ln.ingID)
				if err != nil {
					return err
				}
				_, err = tx.Exec(ctx, `
					INSERT INTO stock_logs (
						ingredient_id, movement_type, qty_delta, qty_before, qty_after,
						reference_type, reference_id, reason, created_by
					) VALUES ($1, 'OPNAME_ADJUSTMENT', $2, $3, $4, 'STOCK_OPNAME', $5, $6, $7)
				`, ln.ingID, ln.varianceQty, ln.systemQty, ln.physicalQty, opID.String(), ln.reason, actor.UserID)
				if err != nil {
					return err
				}
			}

			detailViews = append(detailViews, OpnameDetailView{
				ID:             detID,
				IngredientID:   ln.ingID,
				IngredientCode: ln.code,
				IngredientName: ln.name,
				BaseUnit:       ln.baseUnit,
				SystemQty:      ln.systemQty,
				PhysicalQty:    ln.physicalQty,
				VarianceQty:    ln.varianceQty,
				Reason:         ln.reason,
			})
		}

		created = OpnameView{
			ID:           opID,
			OpnameNumber: opNum,
			Status:       status,
			Note:         strings.TrimSpace(req.Note),
			CreatedAt:    createdAt,
			PostedAt:     postedAt,
			Details:      detailViews,
		}

		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "inventory.stock_opname",
			EntityType:    "stock_opname",
			EntityID:      opID.String(),
			Reason:        strings.TrimSpace(req.Note),
			Source:        "INVENTORY_UI",
			NewValue:      map[string]any{"opname_number": opNum, "status": status, "items": len(lines)},
			CorrelationID: corrID,
		})
	})
	return created, err
}

func (s *Service) ListOpnames(ctx context.Context) ([]OpnameView, error) {
	pool := s.txm.Pool()
	rows, err := pool.Query(ctx, `
		SELECT id, opname_number, status, note, created_at, posted_at
		FROM stock_opnames
		ORDER BY created_at DESC
		LIMIT 25
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]OpnameView, 0)
	for rows.Next() {
		var o OpnameView
		if err := rows.Scan(&o.ID, &o.OpnameNumber, &o.Status, &o.Note, &o.CreatedAt, &o.PostedAt); err != nil {
			return nil, err
		}
		o.Details = make([]OpnameDetailView, 0)
		out = append(out, o)
	}
	rows.Close()

	for i := range out {
		dRows, err := pool.Query(ctx, `
			SELECT d.id, d.ingredient_id, i.code, i.name, i.base_unit,
			       d.system_qty::float8, d.physical_qty::float8, d.variance_qty::float8, d.reason
			FROM stock_opname_details d
			JOIN ingredients i ON i.id = d.ingredient_id
			WHERE d.opname_id = $1
			ORDER BY i.code
		`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for dRows.Next() {
			var d OpnameDetailView
			if err := dRows.Scan(&d.ID, &d.IngredientID, &d.IngredientCode, &d.IngredientName, &d.BaseUnit,
				&d.SystemQty, &d.PhysicalQty, &d.VarianceQty, &d.Reason); err != nil {
				dRows.Close()
				return nil, err
			}
			out[i].Details = append(out[i].Details, d)
		}
		dRows.Close()
	}
	return out, nil
}

func (s *Service) ApproveOpname(ctx context.Context, opnameID uuid.UUID, approve bool, actor auth.Principal, corrID string) error {
	if actor.RoleCode != "OWNER" && actor.RoleCode != "DEVELOPER" {
		return httpserver.NewAppError(http.StatusForbidden, "OWNER_ONLY", "Persetujuan stock opname hanya untuk Owner.")
	}
	return s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT status FROM stock_opnames WHERE id = $1 FOR UPDATE`, opnameID).Scan(&status); err != nil {
			return httpserver.NewAppError(http.StatusNotFound, "OPNAME_NOT_FOUND", "Data stock opname tidak ditemukan.")
		}
		if status != "PENDING_APPROVAL" {
			return httpserver.NewAppError(http.StatusConflict, "ALREADY_PROCESSED", "Stock opname sudah diproses.")
		}

		if !approve {
			_, err := tx.Exec(ctx, `UPDATE stock_opnames SET status = 'REJECTED', approved_by = $1, approved_at = NOW() WHERE id = $2`, actor.UserID, opnameID)
			return err
		}

		dRows, err := tx.Query(ctx, `
			SELECT ingredient_id, physical_qty::float8, reason
			FROM stock_opname_details
			WHERE opname_id = $1
		`, opnameID)
		if err != nil {
			return err
		}
		type det struct {
			ingID    uuid.UUID
			physical float64
			reason   string
		}
		var dets []det
		for dRows.Next() {
			var d det
			if err := dRows.Scan(&d.ingID, &d.physical, &d.reason); err != nil {
				dRows.Close()
				return err
			}
			dets = append(dets, d)
		}
		dRows.Close()

		for _, d := range dets {
			var currentOnHand float64
			if err := tx.QueryRow(ctx, `SELECT on_hand_qty::float8 FROM ingredients WHERE id = $1 FOR UPDATE`, d.ingID).Scan(&currentOnHand); err != nil {
				return err
			}
			variance := math.Round((d.physical-currentOnHand)*10000) / 10000
			if _, err := tx.Exec(ctx, `UPDATE ingredients SET on_hand_qty = $1, updated_by = $2, updated_at = NOW() WHERE id = $3`, d.physical, actor.UserID, d.ingID); err != nil {
				return err
			}
			if math.Abs(variance) > 1e-6 {
				if _, err := tx.Exec(ctx, `
					INSERT INTO stock_logs (
						ingredient_id, movement_type, qty_delta, qty_before, qty_after,
						reference_type, reference_id, reason, created_by
					) VALUES ($1, 'OPNAME_ADJUSTMENT', $2, $3, $4, 'STOCK_OPNAME', $5, $6, $7)
				`, d.ingID, variance, currentOnHand, d.physical, opnameID.String(), d.reason, actor.UserID); err != nil {
					return err
				}
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE stock_opnames SET status = 'POSTED', approved_by = $1, approved_at = NOW(), posted_at = NOW()
			WHERE id = $2
		`, actor.UserID, opnameID); err != nil {
			return err
		}

		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "inventory.approve_opname",
			EntityType:    "stock_opname",
			EntityID:      opnameID.String(),
			Source:        "OWNER_APPROVAL",
			NewValue:      map[string]string{"status": "POSTED"},
			CorrelationID: corrID,
		})
	})
}

// ReserveOrderItemsByOrderTx reserves stock for all non-cancelled items of an order that
// haven't been reserved yet (used when a WAITING_PAYMENT order becomes PAID under Pattern 2).
func ReserveOrderItemsByOrderTx(ctx context.Context, tx pgx.Tx, orderID uuid.UUID, allowNegative bool) error {
	var alreadyReserved bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_reservations WHERE order_id = $1)`, orderID).Scan(&alreadyReserved); err != nil {
		return err
	}
	if alreadyReserved {
		return nil
	}

	rows, err := tx.Query(ctx, `
		SELECT id, menu_id, quantity FROM order_items
		WHERE order_id = $1 AND status != 'CANCELLED'
	`, orderID)
	if err != nil {
		return err
	}
	type oi struct {
		id     uuid.UUID
		menuID uuid.UUID
		qty    int
	}
	var items []oi
	for rows.Next() {
		var x oi
		if err := rows.Scan(&x.id, &x.menuID, &x.qty); err != nil {
			rows.Close()
			return err
		}
		items = append(items, x)
	}
	rows.Close()

	for _, it := range items {
		mRows, err := tx.Query(ctx, `
			SELECT modifier_option_id FROM order_items_modifiers
			WHERE order_item_id = $1 AND modifier_option_id IS NOT NULL
		`, it.id)
		if err != nil {
			return err
		}
		var modIDs []uuid.UUID
		for mRows.Next() {
			var mid uuid.UUID
			if err := mRows.Scan(&mid); err == nil {
				modIDs = append(modIDs, mid)
			}
		}
		mRows.Close()

		if err := ReserveForOrderItemTx(ctx, tx, orderID, it.id, it.menuID, it.qty, modIDs, allowNegative); err != nil {
			return err
		}
	}
	return nil
}

// ReserveForOrderItemTx computes menu+modifier recipe requirements, saves recipe snapshot,
// and atomically reserves ingredients inside the caller's transaction (AC-12).
func ReserveForOrderItemTx(ctx context.Context, tx pgx.Tx, orderID, orderItemID, menuID uuid.UUID, qty int, modOptionIDs []uuid.UUID, allowNegative bool) error {
	reqMap := make(map[uuid.UUID]float64)

	rows, err := tx.Query(ctx, `SELECT ingredient_id, qty_required::float8 FROM menu_recipes WHERE menu_id = $1`, menuID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ingID uuid.UUID
		var q float64
		if err := rows.Scan(&ingID, &q); err != nil {
			rows.Close()
			return err
		}
		reqMap[ingID] += q * float64(qty)
	}
	rows.Close()

	if len(modOptionIDs) > 0 {
		mRows, err := tx.Query(ctx, `
			SELECT ingredient_id, qty_delta::float8 FROM modifier_recipes WHERE modifier_option_id = ANY($1)
		`, modOptionIDs)
		if err != nil {
			return err
		}
		for mRows.Next() {
			var ingID uuid.UUID
			var q float64
			if err := mRows.Scan(&ingID, &q); err != nil {
				mRows.Close()
				return err
			}
			reqMap[ingID] += q * float64(qty)
		}
		mRows.Close()
	}

	if len(reqMap) == 0 {
		return nil
	}

	// Deterministic lock order by UUID to prevent deadlocks under concurrent orders
	ingIDs := make([]uuid.UUID, 0, len(reqMap))
	for id, needed := range reqMap {
		if needed > 0 {
			ingIDs = append(ingIDs, id)
		}
	}
	sort.Slice(ingIDs, func(i, j int) bool { return ingIDs[i].String() < ingIDs[j].String() })

	for _, ingID := range ingIDs {
		needed := math.Round(reqMap[ingID]*10000) / 10000
		var name, baseUnit string
		var onHand, reserved, unitCost float64
		if err := tx.QueryRow(ctx, `
			SELECT name, base_unit, on_hand_qty::float8, reserved_qty::float8, unit_cost::float8
			FROM ingredients WHERE id = $1 FOR UPDATE
		`, ingID).Scan(&name, &baseUnit, &onHand, &reserved, &unitCost); err != nil {
			return err
		}

		if !CanReserve(onHand, reserved, needed, allowNegative) {
			return httpserver.NewAppError(http.StatusConflict, "INSUFFICIENT_STOCK", fmt.Sprintf("Stok bahan '%s' tidak mencukupi untuk pesanan ini.", name))
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO order_item_recipe_snapshots (
				order_item_id, ingredient_id, ingredient_name_snapshot, base_unit_snapshot, qty_required, unit_cost_snapshot
			) VALUES ($1, $2, $3, $4, $5, $6)
		`, orderItemID, ingID, name, baseUnit, needed, unitCost); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_reservations (order_id, order_item_id, ingredient_id, qty_reserved, status)
			VALUES ($1, $2, $3, $4, 'ACTIVE')
		`, orderID, orderItemID, ingID, needed); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			UPDATE ingredients SET reserved_qty = reserved_qty + $1, updated_at = NOW() WHERE id = $2
		`, needed, ingID); err != nil {
			return err
		}
	}
	return nil
}

// ConsumeItemReservationTx converts ACTIVE reservations into actual SALE stock_logs when item starts COOKING.
func ConsumeItemReservationTx(ctx context.Context, tx pgx.Tx, orderItemID uuid.UUID, actorID uuid.UUID) error {
	rows, err := tx.Query(ctx, `
		SELECT id, ingredient_id, qty_reserved::float8
		FROM inventory_reservations
		WHERE order_item_id = $1 AND status = 'ACTIVE'
		ORDER BY ingredient_id
		FOR UPDATE
	`, orderItemID)
	if err != nil {
		return err
	}
	type resRow struct {
		id    uuid.UUID
		ingID uuid.UUID
		qty   float64
	}
	var list []resRow
	for rows.Next() {
		var r resRow
		if err := rows.Scan(&r.id, &r.ingID, &r.qty); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()

	for _, r := range list {
		var onHand, reserved, unitCost float64
		if err := tx.QueryRow(ctx, `
			SELECT on_hand_qty::float8, reserved_qty::float8, unit_cost::float8
			FROM ingredients WHERE id = $1 FOR UPDATE
		`, r.ingID).Scan(&onHand, &reserved, &unitCost); err != nil {
			return err
		}
		newOnHand := math.Round((onHand-r.qty)*10000) / 10000
		newReserved := math.Max(0, math.Round((reserved-r.qty)*10000)/10000)

		if _, err := tx.Exec(ctx, `
			UPDATE ingredients SET on_hand_qty = $1, reserved_qty = $2, updated_at = NOW() WHERE id = $3
		`, newOnHand, newReserved, r.ingID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE inventory_reservations SET status = 'CONSUMED', updated_at = NOW() WHERE id = $1
		`, r.id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO stock_logs (
				ingredient_id, movement_type, qty_delta, qty_before, qty_after,
				unit_cost, reference_type, reference_id, reason, created_by
			) VALUES ($1, 'SALE', $2, $3, $4, $5, 'ORDER_ITEM', $6, 'Pemakaian produksi dapur', $7)
		`, r.ingID, -r.qty, onHand, newOnHand, unitCost, orderItemID.String(), actorID); err != nil {
			return err
		}
	}
	return nil
}

// ReleaseOrderReservationsTx releases ACTIVE reservations when an order is cancelled/expired before cooking (AC-13).
func ReleaseOrderReservationsTx(ctx context.Context, tx pgx.Tx, orderID uuid.UUID) error {
	rows, err := tx.Query(ctx, `
		SELECT id, ingredient_id, qty_reserved::float8
		FROM inventory_reservations
		WHERE order_id = $1 AND status = 'ACTIVE'
		ORDER BY ingredient_id
		FOR UPDATE
	`, orderID)
	if err != nil {
		return err
	}
	type resRow struct {
		id    uuid.UUID
		ingID uuid.UUID
		qty   float64
	}
	var list []resRow
	for rows.Next() {
		var r resRow
		if err := rows.Scan(&r.id, &r.ingID, &r.qty); err != nil {
			rows.Close()
			return err
		}
		list = append(list, r)
	}
	rows.Close()

	for _, r := range list {
		if _, err := tx.Exec(ctx, `
			UPDATE ingredients SET reserved_qty = GREATEST(0, reserved_qty - $1), updated_at = NOW() WHERE id = $2
		`, r.qty, r.ingID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE inventory_reservations SET status = 'RELEASED', updated_at = NOW() WHERE id = $1
		`, r.id); err != nil {
			return err
		}
	}
	return nil
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ListIngredients(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListIngredients(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, items)
}

func (h *Handler) ListUnits(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListUnits(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, items)
}

func (h *Handler) ListStockLogs(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.svc.ListStockLogs(r.Context(), page, limit)
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, items)
}

func (h *Handler) RecordMovement(w http.ResponseWriter, r *http.Request) {
	var req RecordMovementRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	updated, err := h.svc.RecordMovement(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, updated)
}

func (h *Handler) ListOpnames(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListOpnames(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, items)
}

func (h *Handler) CreateOpname(w http.ResponseWriter, r *http.Request) {
	var req CreateOpnameRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	created, err := h.svc.CreateOpname(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, created)
}

func (h *Handler) ApproveOpname(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "opnameID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_OPNAME_ID", "ID opname tidak valid.", nil)
		return
	}
	var req ApproveOpnameRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	if err := h.svc.ApproveOpname(r.Context(), id, req.Approve, actor, httpserver.CorrelationID(r.Context())); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]bool{"updated": true})
}

func randomCode(n int) string {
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
