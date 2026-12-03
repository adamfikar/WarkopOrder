-- WarkopOrder POS & Inventory System
-- Migration 000001: Phase 1 Foundation, Auth, Store, Menu, Modifier, Table, Ordering & Audit

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- 1. Store Settings (Single outlet configuration — zero hardcoded rates/timeouts)
CREATE TABLE store_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    outlet_name TEXT NOT NULL DEFAULT 'WarkopOrder',
    outlet_tagline TEXT NOT NULL DEFAULT 'Kopi Tubruk, Gorengan Hangat & Mie Rebus',
    address TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta',
    tax_rate_percent NUMERIC(5,2) NOT NULL DEFAULT 0.00 CHECK (tax_rate_percent >= 0 AND tax_rate_percent <= 100),
    service_charge_percent NUMERIC(5,2) NOT NULL DEFAULT 0.00 CHECK (service_charge_percent >= 0 AND service_charge_percent <= 100),
    packaging_fee_amount NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (packaging_fee_amount >= 0),
    rounding_unit INTEGER NOT NULL DEFAULT 1 CHECK (rounding_unit IN (1, 50, 100, 500, 1000)),
    qris_expiry_minutes INTEGER NOT NULL DEFAULT 10 CHECK (qris_expiry_minutes > 0),
    cash_expiry_minutes INTEGER NOT NULL DEFAULT 15 CHECK (cash_expiry_minutes > 0),
    require_payment_before_kitchen_qris BOOLEAN NOT NULL DEFAULT TRUE,
    require_payment_before_kitchen_cash BOOLEAN NOT NULL DEFAULT TRUE,
    allow_negative_stock BOOLEAN NOT NULL DEFAULT FALSE,
    refund_approval_threshold NUMERIC(14,2) NOT NULL DEFAULT 50000.00 CHECK (refund_approval_threshold >= 0),
    opname_approval_variance_threshold NUMERIC(14,4) NOT NULL DEFAULT 5.0000 CHECK (opname_approval_variance_threshold >= 0),
    updated_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Identity & RBAC
CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE CHECK (code IN ('OWNER', 'CASHIER', 'KITCHEN')),
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE role_permissions (
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE user_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username TEXT NOT NULL UNIQUE,
    full_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role_id UUID NOT NULL REFERENCES roles(id),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_login_at TIMESTAMPTZ,
    created_by UUID,
    updated_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE auth_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES user_profiles(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    user_agent TEXT NOT NULL DEFAULT '',
    ip_address TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_auth_sessions_user_id ON auth_sessions(user_id);
CREATE INDEX idx_auth_sessions_expires_at ON auth_sessions(expires_at);

-- 3. Tables, QR Tokens & Table Sessions
CREATE TABLE tables (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    capacity SMALLINT NOT NULL DEFAULT 4 CHECK (capacity > 0),
    status TEXT NOT NULL DEFAULT 'AVAILABLE' CHECK (status IN ('AVAILABLE', 'OCCUPIED', 'NEEDS_CLEANING', 'MAINTENANCE')),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID REFERENCES user_profiles(id),
    updated_by UUID REFERENCES user_profiles(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE qr_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    table_id UUID NOT NULL REFERENCES tables(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    label TEXT NOT NULL DEFAULT '',
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_by UUID REFERENCES user_profiles(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_qr_tokens_table_id ON qr_tokens(table_id);

CREATE TABLE table_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    table_id UUID NOT NULL REFERENCES tables(id),
    status TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'CLOSED', 'FORCE_CLOSED')),
    opened_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    closed_at TIMESTAMPTZ,
    opened_by_source TEXT NOT NULL DEFAULT 'CUSTOMER_QR' CHECK (opened_by_source IN ('CUSTOMER_QR', 'CASHIER_WALK_IN')),
    closed_by UUID REFERENCES user_profiles(id),
    close_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
-- Guarantee at most 1 ACTIVE session per table at the database level
CREATE UNIQUE INDEX uq_table_sessions_active_table ON table_sessions(table_id) WHERE status = 'ACTIVE';
CREATE INDEX idx_table_sessions_table_id ON table_sessions(table_id);

-- 4. Menu, Categories, Price History & Modifiers
CREATE TABLE menu_categories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID REFERENCES user_profiles(id),
    updated_by UUID REFERENCES user_profiles(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE menus (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    category_id UUID NOT NULL REFERENCES menu_categories(id),
    sku TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    base_price NUMERIC(14,2) NOT NULL CHECK (base_price >= 0),
    image_url TEXT NOT NULL DEFAULT '',
    prep_time_minutes SMALLINT NOT NULL DEFAULT 5 CHECK (prep_time_minutes >= 0),
    is_available BOOLEAN NOT NULL DEFAULT TRUE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_by UUID REFERENCES user_profiles(id),
    updated_by UUID REFERENCES user_profiles(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_menus_category_id ON menus(category_id);

CREATE TABLE menu_price_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    menu_id UUID NOT NULL REFERENCES menus(id),
    old_price NUMERIC(14,2) NOT NULL,
    new_price NUMERIC(14,2) NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    changed_by UUID REFERENCES user_profiles(id),
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_menu_price_history_menu_id ON menu_price_history(menu_id);

CREATE TABLE modifier_groups (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    selection_type TEXT NOT NULL DEFAULT 'SINGLE' CHECK (selection_type IN ('SINGLE', 'MULTIPLE')),
    is_required BOOLEAN NOT NULL DEFAULT FALSE,
    min_select SMALLINT NOT NULL DEFAULT 0 CHECK (min_select >= 0),
    max_select SMALLINT NOT NULL DEFAULT 1 CHECK (max_select >= 1),
    sort_order INTEGER NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (min_select <= max_select)
);

CREATE TABLE modifier_options (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id UUID NOT NULL REFERENCES modifier_groups(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    price_delta NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (price_delta >= 0),
    is_available BOOLEAN NOT NULL DEFAULT TRUE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_modifier_options_group_id ON modifier_options(group_id);

CREATE TABLE menu_modifier_groups (
    menu_id UUID NOT NULL REFERENCES menus(id) ON DELETE CASCADE,
    modifier_group_id UUID NOT NULL REFERENCES modifier_groups(id) ON DELETE CASCADE,
    sort_order INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (menu_id, modifier_group_id)
);

-- 5. Orders & Order Item Snapshots
CREATE TABLE orders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_number TEXT NOT NULL UNIQUE,
    order_token_hash TEXT NOT NULL UNIQUE,
    order_type TEXT NOT NULL CHECK (order_type IN ('DINE_IN', 'TAKEAWAY')),
    source TEXT NOT NULL CHECK (source IN ('CUSTOMER_QR', 'CASHIER_WALK_IN')),
    table_id UUID REFERENCES tables(id),
    table_session_id UUID REFERENCES table_sessions(id),
    customer_name TEXT NOT NULL DEFAULT '',
    customer_note TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('WAITING_PAYMENT', 'NEW', 'COOKING', 'READY', 'SERVED', 'CANCELLED')),
    payment_status TEXT NOT NULL DEFAULT 'UNPAID' CHECK (payment_status IN ('UNPAID', 'PARTIALLY_PAID', 'PAID', 'EXPIRED', 'PARTIALLY_REFUNDED', 'REFUNDED', 'REQUIRES_REVIEW')),
    payment_method TEXT NOT NULL CHECK (payment_method IN ('QRIS', 'CASH')),
    subtotal_amount NUMERIC(14,2) NOT NULL CHECK (subtotal_amount >= 0),
    discount_amount NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (discount_amount >= 0),
    tax_rate_percent NUMERIC(5,2) NOT NULL DEFAULT 0.00,
    tax_amount NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (tax_amount >= 0),
    service_charge_percent NUMERIC(5,2) NOT NULL DEFAULT 0.00,
    service_charge_amount NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (service_charge_amount >= 0),
    packaging_fee_amount NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (packaging_fee_amount >= 0),
    total_amount NUMERIC(14,2) NOT NULL CHECK (total_amount >= 0),
    idempotency_key TEXT UNIQUE,
    expires_at TIMESTAMPTZ,
    created_by UUID REFERENCES user_profiles(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_orders_table_session_id ON orders(table_session_id);
CREATE INDEX idx_orders_status ON orders(status);
CREATE INDEX idx_orders_payment_status ON orders(payment_status);
CREATE INDEX idx_orders_created_at ON orders(created_at DESC);

CREATE TABLE order_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    menu_id UUID NOT NULL REFERENCES menus(id),
    menu_name_snapshot TEXT NOT NULL,
    base_price_snapshot NUMERIC(14,2) NOT NULL CHECK (base_price_snapshot >= 0),
    quantity INTEGER NOT NULL CHECK (quantity > 0),
    modifiers_total_snapshot NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (modifiers_total_snapshot >= 0),
    line_subtotal NUMERIC(14,2) NOT NULL CHECK (line_subtotal >= 0),
    discount_amount NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (discount_amount >= 0),
    tax_amount NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (tax_amount >= 0),
    final_amount NUMERIC(14,2) NOT NULL CHECK (final_amount >= 0),
    item_note TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'NEW' CHECK (status IN ('NEW', 'COOKING', 'READY', 'SERVED', 'CANCELLED')),
    prep_time_minutes_snapshot SMALLINT NOT NULL DEFAULT 5,
    accepted_at TIMESTAMPTZ,
    cooking_started_at TIMESTAMPTZ,
    ready_at TIMESTAMPTZ,
    served_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    cancel_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_order_items_order_id ON order_items(order_id);
CREATE INDEX idx_order_items_status ON order_items(status);

CREATE TABLE order_items_modifiers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_item_id UUID NOT NULL REFERENCES order_items(id) ON DELETE RESTRICT,
    modifier_group_id UUID REFERENCES modifier_groups(id),
    modifier_option_id UUID REFERENCES modifier_options(id),
    group_name_snapshot TEXT NOT NULL,
    option_name_snapshot TEXT NOT NULL,
    price_delta_snapshot NUMERIC(14,2) NOT NULL DEFAULT 0.00,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_order_items_modifiers_item_id ON order_items_modifiers(order_item_id);

-- 6. Immutable Audit & Status Logs
CREATE TABLE order_status_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    order_item_id UUID REFERENCES order_items(id) ON DELETE RESTRICT,
    old_status TEXT NOT NULL DEFAULT '',
    new_status TEXT NOT NULL,
    actor_type TEXT NOT NULL CHECK (actor_type IN ('CUSTOMER', 'STAFF', 'SYSTEM', 'PROVIDER')),
    actor_id UUID,
    reason TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT '',
    correlation_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_order_status_logs_order_id ON order_status_logs(order_id);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_type TEXT NOT NULL CHECK (actor_type IN ('CUSTOMER', 'STAFF', 'SYSTEM', 'PROVIDER')),
    actor_id UUID,
    action TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    reason TEXT NOT NULL DEFAULT '',
    source TEXT NOT NULL DEFAULT '',
    old_value JSONB,
    new_value JSONB,
    correlation_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_audit_logs_entity ON audit_logs(entity_type, entity_id);
CREATE INDEX idx_audit_logs_created_at ON audit_logs(created_at DESC);

-- 7. Idempotency Store
CREATE TABLE idempotency_keys (
    scope TEXT NOT NULL,
    key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    response_status INTEGER NOT NULL,
    response_body JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (scope, key)
);
CREATE INDEX idx_idempotency_keys_expires_at ON idempotency_keys(expires_at);
