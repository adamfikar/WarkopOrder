-- Rollback Migration 000002
DROP INDEX IF EXISTS idx_order_items_kds_status;
DROP INDEX IF EXISTS idx_orders_active_queue;
DROP TABLE IF EXISTS payment_allocations;
DROP TABLE IF EXISTS payments;
