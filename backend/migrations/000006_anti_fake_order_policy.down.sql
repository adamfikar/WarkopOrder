-- Rollback Migration 000006
ALTER TABLE store_settings
    DROP COLUMN IF EXISTS max_pending_orders_per_table,
    DROP COLUMN IF EXISTS require_open_shift_for_qr;
