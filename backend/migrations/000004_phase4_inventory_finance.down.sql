-- Rollback Migration 000004
DROP TABLE IF EXISTS expenses;
DROP TABLE IF EXISTS cash_movements;
DROP TABLE IF EXISTS cashier_shifts;
DROP TABLE IF EXISTS stock_opname_details;
DROP TABLE IF EXISTS stock_opnames;
DROP TABLE IF EXISTS stock_logs;
DROP TABLE IF EXISTS inventory_reservations;
DROP TABLE IF EXISTS order_item_recipe_snapshots;
DROP TABLE IF EXISTS modifier_recipes;
DROP TABLE IF EXISTS menu_recipes;
DROP TABLE IF EXISTS ingredients;
DROP TABLE IF EXISTS stock_units;
