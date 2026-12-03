package menu

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"warkoporder/internal/platform/database"
	"warkoporder/internal/platform/httpserver"
)

type Category struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	SortOrder int       `json:"sort_order"`
}

type ModifierOption struct {
	ID          uuid.UUID `json:"id"`
	GroupID     uuid.UUID `json:"group_id"`
	Name        string    `json:"name"`
	PriceDelta  float64   `json:"price_delta"`
	IsAvailable bool      `json:"is_available"`
	SortOrder   int       `json:"sort_order"`
}

type ModifierGroup struct {
	ID            uuid.UUID        `json:"id"`
	Name          string           `json:"name"`
	SelectionType string           `json:"selection_type"`
	IsRequired    bool             `json:"is_required"`
	MinSelect     int              `json:"min_select"`
	MaxSelect     int              `json:"max_select"`
	SortOrder     int              `json:"sort_order"`
	Options       []ModifierOption `json:"options"`
}

type MenuItem struct {
	ID              uuid.UUID       `json:"id"`
	CategoryID      uuid.UUID       `json:"category_id"`
	SKU             string          `json:"sku"`
	Name            string          `json:"name"`
	Description     string          `json:"description"`
	BasePrice       float64         `json:"base_price"`
	ImageURL        string          `json:"image_url"`
	PrepTimeMinutes int             `json:"prep_time_minutes"`
	IsAvailable     bool            `json:"is_available"`
	SortOrder       int             `json:"sort_order"`
	ModifierGroups  []ModifierGroup `json:"modifier_groups"`
}

type CatalogResponse struct {
	Categories []Category `json:"categories"`
	Menus      []MenuItem `json:"menus"`
}

type Repository struct{}

func NewRepository() *Repository {
	return &Repository{}
}

func (r *Repository) GetPublicCatalog(ctx context.Context, db database.DBTX) (CatalogResponse, error) {
	catRows, err := db.Query(ctx, `
		SELECT id, name, slug, sort_order
		FROM menu_categories
		WHERE is_active = TRUE
		ORDER BY sort_order, name
	`)
	if err != nil {
		return CatalogResponse{}, err
	}
	defer catRows.Close()

	categories := make([]Category, 0)
	for catRows.Next() {
		var c Category
		if err := catRows.Scan(&c.ID, &c.Name, &c.Slug, &c.SortOrder); err != nil {
			return CatalogResponse{}, err
		}
		categories = append(categories, c)
	}
	if err := catRows.Err(); err != nil {
		return CatalogResponse{}, err
	}

	menuRows, err := db.Query(ctx, `
		SELECT id, category_id, sku, name, description, base_price::float8, image_url,
		       prep_time_minutes, is_available, sort_order
		FROM menus
		WHERE is_active = TRUE
		ORDER BY sort_order, name
	`)
	if err != nil {
		return CatalogResponse{}, err
	}
	defer menuRows.Close()

	menus := make([]MenuItem, 0)
	menuIdx := make(map[uuid.UUID]int)
	for menuRows.Next() {
		var m MenuItem
		if err := menuRows.Scan(
			&m.ID, &m.CategoryID, &m.SKU, &m.Name, &m.Description, &m.BasePrice,
			&m.ImageURL, &m.PrepTimeMinutes, &m.IsAvailable, &m.SortOrder,
		); err != nil {
			return CatalogResponse{}, err
		}
		m.ModifierGroups = make([]ModifierGroup, 0)
		menuIdx[m.ID] = len(menus)
		menus = append(menus, m)
	}
	if err := menuRows.Err(); err != nil {
		return CatalogResponse{}, err
	}

	// Load active modifier groups and options
	optRows, err := db.Query(ctx, `
		SELECT id, group_id, name, price_delta::float8, is_available, sort_order
		FROM modifier_options
		WHERE is_active = TRUE
		ORDER BY sort_order, name
	`)
	if err != nil {
		return CatalogResponse{}, err
	}
	defer optRows.Close()

	optionsByGroup := make(map[uuid.UUID][]ModifierOption)
	for optRows.Next() {
		var o ModifierOption
		if err := optRows.Scan(&o.ID, &o.GroupID, &o.Name, &o.PriceDelta, &o.IsAvailable, &o.SortOrder); err != nil {
			return CatalogResponse{}, err
		}
		optionsByGroup[o.GroupID] = append(optionsByGroup[o.GroupID], o)
	}
	if err := optRows.Err(); err != nil {
		return CatalogResponse{}, err
	}

	mgRows, err := db.Query(ctx, `
		SELECT mmg.menu_id, mg.id, mg.name, mg.selection_type, mg.is_required,
		       mg.min_select, mg.max_select, mmg.sort_order
		FROM menu_modifier_groups mmg
		JOIN modifier_groups mg ON mg.id = mmg.modifier_group_id
		WHERE mg.is_active = TRUE
		ORDER BY mmg.sort_order, mg.sort_order, mg.name
	`)
	if err != nil {
		return CatalogResponse{}, err
	}
	defer mgRows.Close()

	for mgRows.Next() {
		var menuID uuid.UUID
		var g ModifierGroup
		if err := mgRows.Scan(
			&menuID, &g.ID, &g.Name, &g.SelectionType, &g.IsRequired,
			&g.MinSelect, &g.MaxSelect, &g.SortOrder,
		); err != nil {
			return CatalogResponse{}, err
		}
		g.Options = optionsByGroup[g.ID]
		if g.Options == nil {
			g.Options = make([]ModifierOption, 0)
		}
		if idx, ok := menuIdx[menuID]; ok {
			menus[idx].ModifierGroups = append(menus[idx].ModifierGroups, g)
		}
	}
	if err := mgRows.Err(); err != nil {
		return CatalogResponse{}, err
	}

	return CatalogResponse{Categories: categories, Menus: menus}, nil
}

type Service struct {
	txm  *database.TxManager
	repo *Repository
}

func NewService(txm *database.TxManager, repo *Repository) *Service {
	return &Service{txm: txm, repo: repo}
}

func (s *Service) GetPublicCatalog(ctx context.Context) (CatalogResponse, error) {
	return s.repo.GetPublicCatalog(ctx, s.txm.Pool())
}

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) GetPublicMenu(w http.ResponseWriter, r *http.Request) {
	catalog, err := h.svc.GetPublicCatalog(r.Context())
	if err != nil {
		httpserver.HandleError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, catalog)
}
