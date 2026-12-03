package developer

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"warkoporder/internal/audit"
	"warkoporder/internal/auth"
	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
	"warkoporder/internal/platform/security"
)

type StaffAccountView struct {
	ID          uuid.UUID  `json:"id"`
	Username    string     `json:"username"`
	FullName    string     `json:"full_name"`
	RoleCode    string     `json:"role_code"`
	RoleName    string     `json:"role_name"`
	IsActive    bool       `json:"is_active"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type CreateStaffRequest struct {
	Username string `json:"username" validate:"required,min=3,max=40"`
	FullName string `json:"full_name" validate:"required,min=2,max=100"`
	Password string `json:"password" validate:"required,min=6,max=100"`
	RoleCode string `json:"role_code" validate:"required,oneof=OWNER CASHIER KITCHEN DEVELOPER"`
}

type UpdateStaffRequest struct {
	IsActive    *bool  `json:"is_active"`
	NewPassword string `json:"new_password" validate:"omitempty,min=6,max=100"`
}

type CreateCategoryRequest struct {
	Name      string `json:"name" validate:"required,min=2,max=80"`
	Slug      string `json:"slug" validate:"required,min=2,max=80"`
	SortOrder int    `json:"sort_order" validate:"gte=0"`
}

type CreateMenuRequest struct {
	CategoryID      uuid.UUID `json:"category_id" validate:"required"`
	SKU             string    `json:"sku" validate:"required,min=2,max=40"`
	Name            string    `json:"name" validate:"required,min=2,max=120"`
	Description     string    `json:"description" validate:"max=300"`
	BasePrice       float64   `json:"base_price" validate:"gte=0"`
	PrepTimeMinutes int       `json:"prep_time_minutes" validate:"gte=0,lte=120"`
}

type CreateTableRequest struct {
	Code     string `json:"code" validate:"required,min=2,max=20"`
	Name     string `json:"name" validate:"required,min=2,max=80"`
	Capacity int    `json:"capacity" validate:"required,gte=1,lte=30"`
}

type TableQRCreatedResponse struct {
	TableID  uuid.UUID `json:"table_id"`
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	RawToken string    `json:"raw_token"`
}

type CreateIngredientRequest struct {
	Code        string  `json:"code" validate:"required,min=2,max=40"`
	Name        string  `json:"name" validate:"required,min=2,max=120"`
	BaseUnit    string  `json:"base_unit" validate:"required,oneof=gram ml pcs"`
	InitialQty  float64 `json:"initial_qty" validate:"gte=0"`
	MinStockQty float64 `json:"min_stock_qty" validate:"gte=0"`
	UnitCost    float64 `json:"unit_cost" validate:"gte=0"`
}

type Service struct {
	txm      *database.TxManager
	auditRec *audit.Recorder
}

func NewService(txm *database.TxManager, auditRec *audit.Recorder) *Service {
	return &Service{txm: txm, auditRec: auditRec}
}

func (s *Service) ListStaff(ctx context.Context) ([]StaffAccountView, error) {
	rows, err := s.txm.Pool().Query(ctx, `
		SELECT u.id, u.username, u.full_name, r.code, r.name, u.is_active, u.last_login_at, u.created_at
		FROM user_profiles u
		JOIN roles r ON r.id = u.role_id
		ORDER BY r.code, u.username
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]StaffAccountView, 0)
	for rows.Next() {
		var v StaffAccountView
		if err := rows.Scan(&v.ID, &v.Username, &v.FullName, &v.RoleCode, &v.RoleName, &v.IsActive, &v.LastLoginAt, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) CreateStaff(ctx context.Context, req CreateStaffRequest, actor auth.Principal, corrID string) (StaffAccountView, error) {
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return StaffAccountView{}, err
	}

	var created StaffAccountView
	err = s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var roleID uuid.UUID
		var roleName string
		if err := tx.QueryRow(ctx, `SELECT id, name FROM roles WHERE code = $1`, req.RoleCode).Scan(&roleID, &roleName); err != nil {
			return httpserver.NewAppError(http.StatusBadRequest, "INVALID_ROLE", "Role tidak ditemukan.")
		}

		username := strings.ToLower(strings.TrimSpace(req.Username))
		fullName := strings.TrimSpace(req.FullName)
		err := tx.QueryRow(ctx, `
			INSERT INTO user_profiles (username, full_name, password_hash, role_id, created_by)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, is_active, created_at
		`, username, fullName, hash, roleID, actor.UserID).Scan(&created.ID, &created.IsActive, &created.CreatedAt)
		if err != nil {
			return httpserver.NewAppError(http.StatusConflict, "USERNAME_EXISTS", "Username sudah digunakan.")
		}
		created.Username = username
		created.FullName = fullName
		created.RoleCode = req.RoleCode
		created.RoleName = roleName

		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "dev.create_staff",
			EntityType:    "user_profile",
			EntityID:      created.ID.String(),
			Source:        "DEV_CONSOLE",
			NewValue:      map[string]string{"username": username, "role": req.RoleCode},
			CorrelationID: corrID,
		})
	})
	return created, err
}

func (s *Service) UpdateStaff(ctx context.Context, targetID uuid.UUID, req UpdateStaffRequest, actor auth.Principal, corrID string) error {
	return s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		if req.IsActive != nil {
			if targetID == actor.UserID && !*req.IsActive {
				return httpserver.NewAppError(http.StatusBadRequest, "CANNOT_DISABLE_SELF", "Tidak dapat menonaktifkan akun sendiri.")
			}
			if _, err := tx.Exec(ctx, `UPDATE user_profiles SET is_active = $1, updated_by = $2, updated_at = NOW() WHERE id = $3`, *req.IsActive, actor.UserID, targetID); err != nil {
				return err
			}
			if !*req.IsActive {
				_, _ = tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, targetID)
			}
		}

		if strings.TrimSpace(req.NewPassword) != "" {
			hash, err := security.HashPassword(req.NewPassword)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE user_profiles SET password_hash = $1, updated_by = $2, updated_at = NOW() WHERE id = $3`, hash, actor.UserID, targetID); err != nil {
				return err
			}
			_, _ = tx.Exec(ctx, `UPDATE auth_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, targetID)
		}

		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "dev.update_staff",
			EntityType:    "user_profile",
			EntityID:      targetID.String(),
			Source:        "DEV_CONSOLE",
			NewValue:      map[string]any{"is_active": req.IsActive, "password_reset": req.NewPassword != ""},
			CorrelationID: corrID,
		})
	})
}

func (s *Service) CreateCategory(ctx context.Context, req CreateCategoryRequest, actor auth.Principal, corrID string) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		slug := strings.ToLower(strings.TrimSpace(req.Slug))
		err := tx.QueryRow(ctx, `
			INSERT INTO menu_categories (name, slug, sort_order, created_by)
			VALUES ($1, $2, $3, $4)
			RETURNING id
		`, strings.TrimSpace(req.Name), slug, req.SortOrder, actor.UserID).Scan(&id)
		if err != nil {
			return httpserver.NewAppError(http.StatusConflict, "CATEGORY_EXISTS", "Slug kategori sudah digunakan.")
		}
		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "dev.create_category",
			EntityType:    "menu_category",
			EntityID:      id.String(),
			Source:        "DEV_CONSOLE",
			NewValue:      map[string]string{"name": req.Name, "slug": slug},
			CorrelationID: corrID,
		})
	})
	return id, err
}

func (s *Service) CreateMenu(ctx context.Context, req CreateMenuRequest, actor auth.Principal, corrID string) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		sku := strings.ToUpper(strings.TrimSpace(req.SKU))
		err := tx.QueryRow(ctx, `
			INSERT INTO menus (category_id, sku, name, description, base_price, prep_time_minutes, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id
		`, req.CategoryID, sku, strings.TrimSpace(req.Name), strings.TrimSpace(req.Description), req.BasePrice, req.PrepTimeMinutes, actor.UserID).Scan(&id)
		if err != nil {
			return httpserver.NewAppError(http.StatusConflict, "MENU_EXISTS", "SKU menu sudah digunakan atau kategori tidak valid.")
		}
		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "dev.create_menu",
			EntityType:    "menu",
			EntityID:      id.String(),
			Source:        "DEV_CONSOLE",
			NewValue:      map[string]any{"sku": sku, "name": req.Name, "base_price": req.BasePrice},
			CorrelationID: corrID,
		})
	})
	return id, err
}

func (s *Service) DeactivateMenu(ctx context.Context, menuID uuid.UUID, actor auth.Principal, corrID string) error {
	return s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE menus SET is_active = FALSE, is_available = FALSE, updated_by = $1, updated_at = NOW() WHERE id = $2`, actor.UserID, menuID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return httpserver.NewAppError(http.StatusNotFound, "MENU_NOT_FOUND", "Menu tidak ditemukan.")
		}
		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "dev.deactivate_menu",
			EntityType:    "menu",
			EntityID:      menuID.String(),
			Source:        "DEV_CONSOLE",
			CorrelationID: corrID,
		})
	})
}

func (s *Service) CreateTableWithQR(ctx context.Context, req CreateTableRequest, actor auth.Principal, corrID string) (TableQRCreatedResponse, error) {
	rawToken, err := security.GenerateRandomToken(16)
	if err != nil {
		return TableQRCreatedResponse{}, err
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	fullToken := "wk-" + strings.ToLower(code) + "-" + rawToken[:12]

	var resp TableQRCreatedResponse
	err = s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var tableID uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO tables (code, name, capacity, status, created_by)
			VALUES ($1, $2, $3, 'AVAILABLE', $4)
			RETURNING id
		`, code, strings.TrimSpace(req.Name), req.Capacity, actor.UserID).Scan(&tableID)
		if err != nil {
			return httpserver.NewAppError(http.StatusConflict, "TABLE_EXISTS", "Kode meja sudah digunakan.")
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO qr_tokens (table_id, token_hash, label, is_active, created_by)
			VALUES ($1, $2, $3, TRUE, $4)
		`, tableID, security.HashToken(fullToken), "QR "+code, actor.UserID); err != nil {
			return err
		}

		resp = TableQRCreatedResponse{
			TableID:  tableID,
			Code:     code,
			Name:     strings.TrimSpace(req.Name),
			RawToken: fullToken,
		}
		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "dev.create_table",
			EntityType:    "table",
			EntityID:      tableID.String(),
			Source:        "DEV_CONSOLE",
			NewValue:      map[string]any{"code": code, "name": req.Name, "capacity": req.Capacity},
			CorrelationID: corrID,
		})
	})
	return resp, err
}

func (s *Service) RotateTableQR(ctx context.Context, tableID uuid.UUID, actor auth.Principal, corrID string) (TableQRCreatedResponse, error) {
	rawToken, err := security.GenerateRandomToken(16)
	if err != nil {
		return TableQRCreatedResponse{}, err
	}

	var resp TableQRCreatedResponse
	err = s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		var code, name string
		if err := tx.QueryRow(ctx, `SELECT code, name FROM tables WHERE id = $1`, tableID).Scan(&code, &name); err != nil {
			return httpserver.NewAppError(http.StatusNotFound, "TABLE_NOT_FOUND", "Meja tidak ditemukan.")
		}

		fullToken := "wk-" + strings.ToLower(code) + "-" + rawToken[:12]

		if _, err := tx.Exec(ctx, `
			UPDATE qr_tokens SET is_active = FALSE, revoked_at = NOW()
			WHERE table_id = $1 AND is_active = TRUE
		`, tableID); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO qr_tokens (table_id, token_hash, label, is_active, created_by)
			VALUES ($1, $2, $3, TRUE, $4)
		`, tableID, security.HashToken(fullToken), "QR Rotated "+code, actor.UserID); err != nil {
			return err
		}

		resp = TableQRCreatedResponse{
			TableID:  tableID,
			Code:     code,
			Name:     name,
			RawToken: fullToken,
		}
		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "dev.rotate_qr",
			EntityType:    "table",
			EntityID:      tableID.String(),
			Source:        "DEV_CONSOLE",
			CorrelationID: corrID,
		})
	})
	return resp, err
}

func (s *Service) CreateIngredient(ctx context.Context, req CreateIngredientRequest, actor auth.Principal, corrID string) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.txm.WithTx(ctx, func(tx pgx.Tx) error {
		code := strings.ToUpper(strings.TrimSpace(req.Code))
		err := tx.QueryRow(ctx, `
			INSERT INTO ingredients (code, name, base_unit, on_hand_qty, min_stock_qty, unit_cost, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id
		`, code, strings.TrimSpace(req.Name), req.BaseUnit, req.InitialQty, req.MinStockQty, req.UnitCost, actor.UserID).Scan(&id)
		if err != nil {
			return httpserver.NewAppError(http.StatusConflict, "INGREDIENT_EXISTS", "Kode bahan baku sudah digunakan.")
		}
		if req.InitialQty > 0 {
			_, _ = tx.Exec(ctx, `
				INSERT INTO stock_logs (ingredient_id, movement_type, qty_delta, qty_before, qty_after, unit_cost, reference_type, reason, created_by)
				VALUES ($1, 'RESTOCK', $2, 0, $2, $3, 'INITIAL', 'Stok awal bahan baku baru', $4)
			`, id, req.InitialQty, req.UnitCost, actor.UserID)
		}
		return s.auditRec.RecordAudit(ctx, tx, audit.Entry{
			ActorType:     "STAFF",
			ActorID:       &actor.UserID,
			Action:        "dev.create_ingredient",
			EntityType:    "ingredient",
			EntityID:      id.String(),
			Source:        "DEV_CONSOLE",
			NewValue:      map[string]any{"code": code, "name": req.Name, "base_unit": req.BaseUnit},
			CorrelationID: corrID,
		})
	})
	return id, err
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ListStaff(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListStaff(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, items)
}

func (h *Handler) CreateStaff(w http.ResponseWriter, r *http.Request) {
	var req CreateStaffRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	created, err := h.svc.CreateStaff(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, created)
}

func (h *Handler) UpdateStaff(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "userID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_USER_ID", "ID staf tidak valid.", nil)
		return
	}
	var req UpdateStaffRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	if err := h.svc.UpdateStaff(r.Context(), id, req, actor, httpserver.CorrelationID(r.Context())); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]bool{"updated": true})
}

func (h *Handler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	var req CreateCategoryRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	id, err := h.svc.CreateCategory(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, map[string]uuid.UUID{"id": id})
}

func (h *Handler) CreateMenu(w http.ResponseWriter, r *http.Request) {
	var req CreateMenuRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	id, err := h.svc.CreateMenu(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, map[string]uuid.UUID{"id": id})
}

func (h *Handler) DeactivateMenu(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "menuID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_MENU_ID", "ID menu tidak valid.", nil)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	if err := h.svc.DeactivateMenu(r.Context(), id, actor, httpserver.CorrelationID(r.Context())); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]bool{"deactivated": true})
}

func (h *Handler) CreateTable(w http.ResponseWriter, r *http.Request) {
	var req CreateTableRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	resp, err := h.svc.CreateTableWithQR(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, resp)
}

func (h *Handler) RotateTableQR(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "tableID"))
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "INVALID_TABLE_ID", "ID meja tidak valid.", nil)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	resp, err := h.svc.RotateTableQR(r.Context(), id, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, resp)
}

func (h *Handler) CreateIngredient(w http.ResponseWriter, r *http.Request) {
	var req CreateIngredientRequest
	if err := httpserver.DecodeAndValidate(r, &req); err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	actor, _ := auth.PrincipalFromContext(r.Context())
	id, err := h.svc.CreateIngredient(r.Context(), req, actor, httpserver.CorrelationID(r.Context()))
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, map[string]uuid.UUID{"id": id})
}
