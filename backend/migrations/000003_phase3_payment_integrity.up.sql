-- WarkopOrder POS & Inventory System
-- Migration 000003: Phase 3 Payment Integrity (Duitku QRIS, Attempts, Webhook Logs, Refunds)

CREATE TABLE payment_attempts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    merchant_order_id TEXT NOT NULL UNIQUE,
    provider TEXT NOT NULL DEFAULT 'DUITKU_QRIS',
    payment_method_code TEXT NOT NULL DEFAULT 'SP',
    requested_amount NUMERIC(14,2) NOT NULL CHECK (requested_amount > 0),
    provider_reference TEXT UNIQUE,
    qr_string TEXT NOT NULL DEFAULT '',
    payment_url TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'CREATED' CHECK (status IN ('CREATED', 'PENDING', 'SUCCESS', 'FAILED', 'EXPIRED', 'REVIEW_REQUIRED')),
    is_late_paid BOOLEAN NOT NULL DEFAULT FALSE,
    review_note TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    provider_paid_at TIMESTAMPTZ,
    callback_received_at TIMESTAMPTZ,
    raw_request JSONB,
    raw_response JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_payment_attempts_order_id ON payment_attempts(order_id);
CREATE INDEX idx_payment_attempts_status ON payment_attempts(status);

CREATE TABLE payment_webhook_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider TEXT NOT NULL DEFAULT 'DUITKU',
    event_key TEXT NOT NULL UNIQUE,
    merchant_order_id TEXT NOT NULL DEFAULT '',
    provider_reference TEXT NOT NULL DEFAULT '',
    result_code TEXT NOT NULL DEFAULT '',
    reported_amount NUMERIC(14,2) NOT NULL DEFAULT 0.00,
    signature_valid BOOLEAN NOT NULL DEFAULT FALSE,
    processing_status TEXT NOT NULL CHECK (processing_status IN ('PROCESSED', 'DUPLICATE', 'INVALID_SIGNATURE', 'AMOUNT_MISMATCH', 'LATE_PAID', 'ERROR')),
    note TEXT NOT NULL DEFAULT '',
    raw_payload JSONB NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_payment_webhook_logs_merchant_order ON payment_webhook_logs(merchant_order_id);
CREATE INDEX idx_payment_webhook_logs_received_at ON payment_webhook_logs(received_at DESC);

CREATE TABLE refunds (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    payment_id UUID REFERENCES payments(id) ON DELETE RESTRICT,
    order_id UUID NOT NULL REFERENCES orders(id) ON DELETE RESTRICT,
    refund_number TEXT NOT NULL UNIQUE,
    method TEXT NOT NULL CHECK (method IN ('CASH', 'QRIS')),
    amount NUMERIC(14,2) NOT NULL CHECK (amount > 0),
    reason TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('PENDING_APPROVAL', 'APPROVED', 'PROCESSING', 'COMPLETED', 'REJECTED', 'FAILED')),
    provider_reference TEXT NOT NULL DEFAULT '',
    requested_by UUID REFERENCES user_profiles(id),
    approved_by UUID REFERENCES user_profiles(id),
    approved_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_refunds_order_id ON refunds(order_id);
CREATE INDEX idx_refunds_status ON refunds(status);
