-- WarkopOrder Phase 1 Seed Data (Idempotent)
-- Default store settings, roles, permissions, sample tables, QR tokens, and warkop menu

-- 1. Store Settings
INSERT INTO store_settings (
    id, outlet_name, outlet_tagline, address, phone, timezone,
    tax_rate_percent, service_charge_percent, packaging_fee_amount,
    rounding_unit, qris_expiry_minutes, cash_expiry_minutes,
    require_payment_before_kitchen_qris, require_payment_before_kitchen_cash,
    allow_negative_stock
) VALUES (
    1,
    'Warkop Nusantara',
    'Kopi Tubruk, Susu Jahe & Indomie Hangat',
    'Jl. Kemang Selatan No. 18, Jakarta Selatan',
    '0812-3456-7890',
    'Asia/Jakarta',
    0.00, 0.00, 0.00,
    1, 10, 15,
    TRUE, TRUE, FALSE
) ON CONFLICT (id) DO NOTHING;

-- 2. Roles
INSERT INTO roles (code, name, description) VALUES
    ('OWNER', 'Owner / Admin', 'Akses penuh manajemen outlet, master data, approval, laporan, dan audit'),
    ('CASHIER', 'Cashier / Waiter', 'Kelola order, walk-in, pembayaran tunai, meja, shift, dan status saji'),
    ('KITCHEN', 'Kitchen / Inventory Staff', 'Kelola KDS produksi dapur, restock, waste, adjustment, dan input stock opname')
ON CONFLICT (code) DO NOTHING;

-- 3. Permissions (Section 5.2)
INSERT INTO permissions (code, description) VALUES
    ('order.create', 'Membuat pesanan baru'),
    ('order.cancel', 'Membatalkan pesanan'),
    ('order.item.update_status', 'Mengubah status item pesanan di KDS/Kasir'),
    ('payment.confirm_cash', 'Mengonfirmasi pembayaran tunai di kasir'),
    ('payment.refund', 'Memproses pengembalian dana'),
    ('table.close_session', 'Menutup sesi meja normal'),
    ('table.force_close_session', 'Menutup paksa sesi meja dengan alasan & audit'),
    ('menu.update_price', 'Mengubah harga menu'),
    ('menu.manage', 'Mengelola kategori, menu, dan modifier'),
    ('inventory.restock', 'Mencatat penambahan stok bahan'),
    ('inventory.adjust', 'Mencatat penyesuaian atau waste stok'),
    ('inventory.approve_opname', 'Menyetujui hasil stock opname'),
    ('cashier.open_shift', 'Membuka shift kasir'),
    ('cashier.close_shift', 'Menutup shift kasir'),
    ('expense.create', 'Mencatat pengeluaran operasional'),
    ('report.view_financial', 'Melihat laporan penjualan dan keuangan'),
    ('staff.manage', 'Mengelola akun staf dan hak akses'),
    ('settings.manage', 'Mengubah pengaturan outlet')
ON CONFLICT (code) DO NOTHING;

-- Role -> Permission Mapping
-- OWNER gets all permissions
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p WHERE r.code = 'OWNER'
ON CONFLICT DO NOTHING;

-- CASHIER permissions
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN (
    'order.create', 'order.cancel', 'order.item.update_status',
    'payment.confirm_cash', 'table.close_session',
    'cashier.open_shift', 'cashier.close_shift', 'expense.create'
) WHERE r.code = 'CASHIER'
ON CONFLICT DO NOTHING;

-- KITCHEN permissions
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN (
    'order.item.update_status', 'inventory.restock', 'inventory.adjust'
) WHERE r.code = 'KITCHEN'
ON CONFLICT DO NOTHING;

-- 4. Tables (8 meja awal) & Development QR Tokens
-- Note: SHA-256 hex hashes for dev QR tokens:
--   Meja 01: wk-meja-01-a7f9c2e1
--   Meja 02: wk-meja-02-b4d8e3f2
--   Meja 03: wk-meja-03-c9a1f5b3
--   Meja 04: wk-meja-04-d2e6a8c4
--   Meja 05: wk-meja-05-e5b9c1d5
--   Meja 06: wk-meja-06-f8c3d4e6
--   Meja 07: wk-meja-07-a1d7e9f7
--   Meja 08: wk-meja-08-b6e2f4a8
INSERT INTO tables (code, name, capacity, status) VALUES
    ('T01', 'Meja 01 (Teras)', 4, 'AVAILABLE'),
    ('T02', 'Meja 02 (Teras)', 4, 'AVAILABLE'),
    ('T03', 'Meja 03 (Dalam)', 4, 'AVAILABLE'),
    ('T04', 'Meja 04 (Dalam)', 4, 'AVAILABLE'),
    ('T05', 'Meja 05 (Dalam)', 6, 'AVAILABLE'),
    ('T06', 'Meja 06 (Pojok)', 2, 'AVAILABLE'),
    ('T07', 'Meja 07 (Bar)', 2, 'AVAILABLE'),
    ('T08', 'Meja 08 (Lesehan)', 6, 'AVAILABLE')
ON CONFLICT (code) DO NOTHING;

INSERT INTO qr_tokens (table_id, token_hash, label, is_active)
SELECT t.id, encode(digest(v.raw_token, 'sha256'), 'hex'), 'QR Awal ' || t.code, TRUE
FROM tables t
JOIN (VALUES
    ('T01', 'wk-meja-01-a7f9c2e1'),
    ('T02', 'wk-meja-02-b4d8e3f2'),
    ('T03', 'wk-meja-03-c9a1f5b3'),
    ('T04', 'wk-meja-04-d2e6a8c4'),
    ('T05', 'wk-meja-05-e5b9c1d5'),
    ('T06', 'wk-meja-06-f8c3d4e6'),
    ('T07', 'wk-meja-07-a1d7e9f7'),
    ('T08', 'wk-meja-08-b6e2f4a8')
) AS v(code, raw_token) ON t.code = v.code
ON CONFLICT (token_hash) DO NOTHING;

-- 5. Menu Categories
INSERT INTO menu_categories (name, slug, sort_order) VALUES
    ('Kopi & Seduhan', 'kopi-seduhan', 1),
    ('Minuman Non-Kopi', 'non-kopi', 2),
    ('Indomie & Hangat', 'indomie-hangat', 3),
    ('Roti & Gorengan', 'roti-gorengan', 4)
ON CONFLICT (slug) DO NOTHING;

-- 6. Sample Menus
INSERT INTO menus (category_id, sku, name, description, base_price, prep_time_minutes, sort_order)
SELECT c.id, m.sku, m.name, m.description, m.base_price, m.prep_time, m.sort_order
FROM menu_categories c
JOIN (VALUES
    ('kopi-seduhan', 'KP-01', 'Kopi Tubruk Robusta', 'Seduhan kopi robusta giling halus khas warkop, wangi dan pekat.', 8000, 3, 1),
    ('kopi-seduhan', 'KP-02', 'Kopi Susu Gula Aren', 'Espresso house blend dengan susu segar dan gula aren asli.', 16000, 4, 2),
    ('kopi-seduhan', 'KP-03', 'Kopi Susu Kental Manis', 'Kopi hitam pekat dipadu susu kental manis klasik.', 10000, 3, 3),
    ('kopi-seduhan', 'KP-04', 'Es Kopi Hitam Americano', 'Kopi hitam bersih tanpa ampas, cocok untuk nongkrong lama.', 14000, 3, 4),
    ('non-kopi', 'NK-01', 'Susu Jahe Merah', 'Jahe merah bakar geprek dengan susu hangat menenangkan.', 12000, 4, 1),
    ('non-kopi', 'NK-02', 'Teh Tarik Warkop', 'Teh melati pekat dikocok berbusa bersama susu creamy.', 10000, 3, 2),
    ('non-kopi', 'NK-03', 'Es Teh Manis Jumbo', 'Teh melati segar ukuran gelas besar.', 6000, 2, 3),
    ('indomie-hangat', 'IM-01', 'Indomie Goreng Telor', 'Indomie goreng klasik dengan telor ceplok/dadar dan bawang goreng.', 14000, 7, 1),
    ('indomie-hangat', 'IM-02', 'Indomie Rebus Kari Kornet', 'Kuah kari kental dengan kornet sapi tumis dan sawi hijau.', 18000, 8, 2),
    ('indomie-hangat', 'IM-03', 'Indomie Nyemek Spesial', 'Dimasak nyemek dengan kecap manis, cabai rawit, dan telor orak-arik.', 17000, 8, 3),
    ('roti-gorengan', 'RG-01', 'Roti Bakar Cokelat Keju', 'Roti tawar tebal panggang mentega, meses cokelat dan keju parut.', 15000, 6, 1),
    ('roti-gorengan', 'RG-02', 'Pisang Goreng Wijen (4 pcs)', 'Pisang kepok manis balut tepung renyah tabur wijen.', 12000, 6, 2),
    ('roti-gorengan', 'RG-03', 'Tempe Mendoan Hangat (4 pcs)', 'Tempe tipis gurih dengan sambal kecap rawit.', 10000, 5, 3)
) AS m(cat_slug, sku, name, description, base_price, prep_time, sort_order)
ON c.slug = m.cat_slug
ON CONFLICT (sku) DO NOTHING;

-- 7. Modifier Groups & Options (Idempotent by deterministic UUIDs)
INSERT INTO modifier_groups (id, name, selection_type, is_required, min_select, max_select, sort_order) VALUES
    ('11111111-1111-1111-1111-111111111101', 'Penyajian Suhu', 'SINGLE', TRUE, 1, 1, 1),
    ('11111111-1111-1111-1111-111111111102', 'Tingkat Gula', 'SINGLE', TRUE, 1, 1, 2),
    ('11111111-1111-1111-1111-111111111103', 'Level Pedas', 'SINGLE', TRUE, 1, 1, 1),
    ('11111111-1111-1111-1111-111111111104', 'Topping Tambahan', 'MULTIPLE', FALSE, 0, 3, 2)
ON CONFLICT (id) DO NOTHING;

INSERT INTO modifier_options (id, group_id, name, price_delta, sort_order) VALUES
    ('22222222-2222-2222-2222-222222222101', '11111111-1111-1111-1111-111111111101', 'Panas', 0, 1),
    ('22222222-2222-2222-2222-222222222102', '11111111-1111-1111-1111-111111111101', 'Es (Dingin)', 2000, 2),
    ('22222222-2222-2222-2222-222222222201', '11111111-1111-1111-1111-111111111102', 'Normal', 0, 1),
    ('22222222-2222-2222-2222-222222222202', '11111111-1111-1111-1111-111111111102', 'Sedikit Gula (Less Sugar)', 0, 2),
    ('22222222-2222-2222-2222-222222222203', '11111111-1111-1111-1111-111111111102', 'Tanpa Gula', 0, 3),
    ('22222222-2222-2222-2222-222222222301', '11111111-1111-1111-1111-111111111103', 'Tidak Pedas', 0, 1),
    ('22222222-2222-2222-2222-222222222302', '11111111-1111-1111-1111-111111111103', 'Sedang', 0, 2),
    ('22222222-2222-2222-2222-222222222303', '11111111-1111-1111-1111-111111111103', 'Pedas Rawit', 2000, 3),
    ('22222222-2222-2222-2222-222222222401', '11111111-1111-1111-1111-111111111104', 'Telor Setengah Matang', 4000, 1),
    ('22222222-2222-2222-2222-222222222402', '11111111-1111-1111-1111-111111111104', 'Kornet Sapi', 5000, 2),
    ('22222222-2222-2222-2222-222222222403', '11111111-1111-1111-1111-111111111104', 'Keju Parut', 4000, 3)
ON CONFLICT (id) DO NOTHING;

-- Attach drink modifiers to coffee & non-coffee menus
INSERT INTO menu_modifier_groups (menu_id, modifier_group_id, sort_order)
SELECT m.id, g.id, g.sort_order
FROM menus m
JOIN menu_categories c ON m.category_id = c.id
JOIN modifier_groups g ON g.id IN (
    '11111111-1111-1111-1111-111111111101',
    '11111111-1111-1111-1111-111111111102'
)
WHERE c.slug IN ('kopi-seduhan', 'non-kopi')
ON CONFLICT DO NOTHING;

-- Attach spice & topping modifiers to Indomie menus
INSERT INTO menu_modifier_groups (menu_id, modifier_group_id, sort_order)
SELECT m.id, g.id, g.sort_order
FROM menus m
JOIN menu_categories c ON m.category_id = c.id
JOIN modifier_groups g ON g.id IN (
    '11111111-1111-1111-1111-111111111103',
    '11111111-1111-1111-1111-111111111104'
)
WHERE c.slug = 'indomie-hangat'
ON CONFLICT DO NOTHING;
