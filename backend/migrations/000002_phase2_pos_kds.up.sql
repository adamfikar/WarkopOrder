-- WarkopOrder POS & Inventory System
-- Migration 000002: Phase 2 Payments (Cash foundation), Payment Allocations & KDS Indexes

CREATE TABLE payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_number TEXT NOT NULL UNIQUE,
    method TEXT NOT NULL CHECK (method IN ('CASH', 'QRIS')),
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    received_amount NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (received_amount >= 0),
    change_amount NUMERIC(14,2) NOT NULL DEFAULT 0.00 CHECK (change_amount >= 0),
    status TEXT NOT NULL CHECK (status IN ('PENDING', 'SUCCESS', 'FAILED', 'REFUNDED', 'REQUIRES_REVIEW')),
    provider_reference TEXT UNIQUE,
    note TEXT NOT NULL DEFAULT '',
    confirmed_by UUID REFERENCES user_profiles(id),
    confirmed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_payments_status ON payments(status);
CREATE INDEX idx_payments_created_at ON payments(created_at DESC);

CREATE TABLE payment_allocations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_id UUID NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    allocated_amount NUMERIC(14,2) NOT NULL CHECK (allocated_amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_payment_allocations_order_id ON payment_allocations(order_id);
CREATE INDEX idx_payment_allocations_payment_id ON payment_allocations(payment_id);

-- Speed up KDS active queue and cashier table lookups
CREATE INDEX IF NOT EXISTS idx_orders_active_queue ON orders(status, created_at ASC)
    WHERE status IN ('WAITING_PAYMENT', 'NEW', 'COOKING', 'READY');
CREATE INDEX IF NOT EXISTS idx_order_items_kds_status ON order_items(status, created_at ASC)
    WHERE status IN ('NEW', 'COOKING', 'READY');
