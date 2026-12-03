-- WarkopOrder POS & Inventory System
-- Migration 000006: Pattern 2 Anti-Fake-Order Dynamic Settings (Owner Configurable)

ALTER TABLE store_settings
    ADD COLUMN IF NOT EXISTS require_open_shift_for_qr BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS max_pending_orders_per_table INTEGER NOT NULL DEFAULT 2
        CHECK (max_pending_orders_per_table >= 0 AND max_pending_orders_per_table <= 50);
