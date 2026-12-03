-- WarkopOrder POS & Inventory System
-- Migration 000004: Phase 4 Inventory, Recipes, Atomic Reservations, Stock Opname, Cashier Shifts & Expenses

-- 1. Stock Units & Conversion
CREATE TABLE stock_units (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    base_unit_code TEXT NOT NULL,
    conversion_factor NUMERIC(14,4) NOT NULL CHECK (conversion_factor > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Ingredients Master
CREATE TABLE ingredients (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    base_unit TEXT NOT NULL,
    on_hand_qty NUMERIC(14,4) NOT NULL DEFAULT 0.0000,
    reserved_qty NUMERIC(14,4) NOT NULL DEFAULT 0.0000 CHECK (reserved_qty >= 0),
    min_stock_qty NUMERIC(14,4) NOT NULL DEFAULT 0.0000 CHECK (min_stock_qty >= 0),
    unit_cost NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (unit_cost >= 0),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID REFERENCES user_profiles(id),
    updated_by UUID REFERENCES user_profiles(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Menu & Modifier Recipes
CREATE TABLE menu_recipes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    menu_id UUID NOT NULL REFERENCES menus(id) ON DELETE CASCADE,
    ingredient_id UUID NOT NULL REFERENCES ingredients(id) ON DELETE RESTRICT,
    qty_required NUMERIC(14,4) NOT NULL CHECK (qty_required > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (menu_id, ingredient_id)
);

CREATE TABLE modifier_recipes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    modifier_option_id UUID NOT NULL REFERENCES modifier_options(id) ON DELETE CASCADE,
    ingredient_id UUID NOT NULL REFERENCES ingredients(id) ON DELETE RESTRICT,
    qty_delta NUMERIC(14,4) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (modifier_option_id, ingredient_id)
);

CREATE TABLE order_item_recipe_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_item_id UUID NOT NULL REFERENCES order_items(id) ON DELETE RESTRICT,
    ingredient_id UUID NOT NULL REFERENCES ingredients(id) ON DELETE RESTRICT,
    ingredient_name_snapshot TEXT NOT NULL,
    base_unit_snapshot TEXT NOT NULL,
    qty_required NUMERIC(14,4) NOT NULL CHECK (qty_required > 0),
    unit_cost_snapshot NUMERIC(14,2) NOT NULL DEFAULT 0.00,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_order_item_recipe_snapshots_item ON order_item_recipe_snapshots(order_item_id);

-- 4. Atomic Inventory Reservations & Immutable Stock Ledger
CREATE TABLE inventory_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    order_item_id UUID NOT NULL REFERENCES order_items(id) ON DELETE RESTRICT,
    ingredient_id UUID NOT NULL REFERENCES ingredients(id) ON DELETE RESTRICT,
    qty_reserved NUMERIC(14,4) NOT NULL CHECK (qty_reserved > 0),
    status TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'CONSUMED', 'RELEASED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_inventory_reservations_order_item ON inventory_reservations(order_item_id);
CREATE INDEX idx_inventory_reservations_active ON inventory_reservations(ingredient_id) WHERE status = 'ACTIVE';

CREATE TABLE stock_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ingredient_id UUID NOT NULL REFERENCES ingredients(id) ON DELETE RESTRICT,
    movement_type TEXT NOT NULL CHECK (movement_type IN ('RESTOCK', 'SALE', 'WASTE', 'ADJUSTMENT', 'OPNAME_ADJUSTMENT', 'REVERSAL')),
    qty_delta NUMERIC(14,4) NOT NULL,
    qty_before NUMERIC(14,4) NOT NULL,
    qty_after NUMERIC(14,4) NOT NULL,
    unit_cost NUMERIC(14,2) NOT NULL DEFAULT 0.00,
    reference_type TEXT NOT NULL DEFAULT '',
    reference_id TEXT NOT NULL DEFAULT '',
    reason TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES user_profiles(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_stock_logs_ingredient_id ON stock_logs(ingredient_id, created_at DESC);

-- 5. Stock Opname (Physical Count & Approval)
CREATE TABLE stock_opnames (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    opname_number TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'PENDING_APPROVAL' CHECK (status IN ('DRAFT', 'PENDING_APPROVAL', 'POSTED', 'REJECTED')),
    note TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES user_profiles(id),
    approved_by UUID REFERENCES user_profiles(id),
    approved_at TIMESTAMPTZ,
    posted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE stock_opname_details (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    opname_id UUID NOT NULL REFERENCES stock_opnames(id) ON DELETE CASCADE,
    ingredient_id UUID NOT NULL REFERENCES ingredients(id) ON DELETE RESTRICT,
    system_qty NUMERIC(14,4) NOT NULL,
    physical_qty NUMERIC(14,4) NOT NULL CHECK (physical_qty >= 0),
    variance_qty NUMERIC(14,4) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_stock_opname_details_opname ON stock_opname_details(opname_id);

-- 6. Cashier Shifts, Cash Movements & Expenses
CREATE TABLE cashier_shifts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shift_number TEXT NOT NULL UNIQUE,
    opened_by UUID NOT NULL REFERENCES user_profiles(id),
    closed_by UUID REFERENCES user_profiles(id),
    status TEXT NOT NULL DEFAULT 'OPEN' CHECK (status IN ('OPEN', 'CLOSED')),
    opening_cash NUMERIC(14,2) NOT NULL CHECK (opening_cash >= 0),
    expected_cash NUMERIC(14,2) NOT NULL DEFAULT 0.00,
    actual_cash NUMERIC(14,2),
    variance_amount NUMERIC(14,2),
    variance_note TEXT NOT NULL DEFAULT '',
    requires_owner_review BOOLEAN NOT NULL DEFAULT FALSE,
    opened_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    closed_at TIMESTAMPTZ
);
-- Single outlet: at most 1 OPEN shift at any time
CREATE UNIQUE INDEX uq_cashier_shifts_single_open ON cashier_shifts(status) WHERE status = 'OPEN';

CREATE TABLE cash_movements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shift_id UUID NOT NULL REFERENCES cashier_shifts(id) ON DELETE RESTRICT,
    movement_type TEXT NOT NULL CHECK (movement_type IN ('OPENING', 'CASH_IN', 'CASH_OUT', 'CASH_SALE', 'CASH_REFUND', 'CLOSING')),
    amount NUMERIC(14,2) NOT NULL CHECK (amount >= 0),
    reference_type TEXT NOT NULL DEFAULT '',
    reference_id TEXT NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    created_by UUID REFERENCES user_profiles(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_cash_movements_shift_id ON cash_movements(shift_id, created_at ASC);

CREATE TABLE expenses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    shift_id UUID REFERENCES cashier_shifts(id) ON DELETE RESTRICT,
    category TEXT NOT NULL,
    description TEXT NOT NULL,
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    paid_from_cash_drawer BOOLEAN NOT NULL DEFAULT TRUE,
    recorded_by UUID NOT NULL REFERENCES user_profiles(id),
    expense_date DATE NOT NULL DEFAULT CURRENT_DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_expenses_date ON expenses(expense_date DESC);
