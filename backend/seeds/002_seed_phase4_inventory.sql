-- WarkopOrder Phase 4 Seed Data: Stock Units, Ingredients & Sample Recipes (Idempotent)

INSERT INTO stock_units (code, name, base_unit_code, conversion_factor) VALUES
    ('gram', 'Gram', 'gram', 1),
    ('kg', 'Kilogram', 'gram', 1000),
    ('ml', 'Mililiter', 'ml', 1),
    ('liter', 'Liter', 'ml', 1000),
    ('pcs', 'Pcs / Buah', 'pcs', 1),
    ('tray', 'Tray Telor (30 pcs)', 'pcs', 30),
    ('dus', 'Dus Indomie (40 pcs)', 'pcs', 40)
ON CONFLICT (code) DO NOTHING;

INSERT INTO ingredients (code, name, base_unit, on_hand_qty, min_stock_qty, unit_cost) VALUES
    ('ING-KOPI', 'Biji Kopi Robusta', 'gram', 2000, 300, 120),
    ('ING-SUSU', 'Susu UHT Full Cream', 'ml', 6000, 1000, 20),
    ('ING-AREN', 'Sirup Gula Aren', 'ml', 1500, 300, 35),
    ('ING-SKM', 'Susu Kental Manis', 'ml', 2000, 400, 25),
    ('ING-TEH', 'Teh Melati Seduh', 'gram', 800, 150, 60),
    ('ING-JAHE', 'Jahe Merah Segar', 'gram', 1000, 200, 45),
    ('ING-MIE-GR', 'Indomie Goreng', 'pcs', 80, 15, 3200),
    ('ING-MIE-RB', 'Indomie Kuah Kari', 'pcs', 60, 15, 3200),
    ('ING-TELOR', 'Telor Ayam', 'pcs', 90, 20, 2000),
    ('ING-KORNET', 'Kornet Sapi', 'gram', 1500, 300, 90),
    ('ING-ROTI', 'Roti Tawar Tebal', 'pcs', 40, 10, 3500),
    ('ING-KEJU', 'Keju Cheddar Parut', 'gram', 1000, 200, 110),
    ('ING-PISANG', 'Pisang Kepok', 'pcs', 60, 15, 1500),
    ('ING-TEMPE', 'Tempe Mendoan', 'pcs', 60, 15, 1000)
ON CONFLICT (code) DO NOTHING;

-- Attach sample recipes to seeded menus
INSERT INTO menu_recipes (menu_id, ingredient_id, qty_required)
SELECT m.id, i.id, v.qty
FROM (VALUES
    ('KP-01', 'ING-KOPI', 15),
    ('KP-02', 'ING-KOPI', 18),
    ('KP-02', 'ING-SUSU', 120),
    ('KP-02', 'ING-AREN', 25),
    ('KP-03', 'ING-KOPI', 15),
    ('KP-03', 'ING-SKM', 35),
    ('KP-04', 'ING-KOPI', 18),
    ('NK-01', 'ING-JAHE', 25),
    ('NK-01', 'ING-SUSU', 150),
    ('NK-02', 'ING-TEH', 8),
    ('NK-02', 'ING-SKM', 35),
    ('NK-03', 'ING-TEH', 6),
    ('IM-01', 'ING-MIE-GR', 1),
    ('IM-01', 'ING-TELOR', 1),
    ('IM-02', 'ING-MIE-RB', 1),
    ('IM-02', 'ING-KORNET', 35),
    ('IM-03', 'ING-MIE-GR', 1),
    ('IM-03', 'ING-TELOR', 1),
    ('RG-01', 'ING-ROTI', 2),
    ('RG-01', 'ING-KEJU', 25),
    ('RG-02', 'ING-PISANG', 4),
    ('RG-03', 'ING-TEMPE', 4)
) AS v(sku, ing_code, qty)
JOIN menus m ON m.sku = v.sku
JOIN ingredients i ON i.code = v.ing_code
ON CONFLICT (menu_id, ingredient_id) DO NOTHING;

-- Attach modifier recipes (extra telor, kornet, keju)
INSERT INTO modifier_recipes (modifier_option_id, ingredient_id, qty_delta)
SELECT v.opt_id::uuid, i.id, v.qty
FROM (VALUES
    ('22222222-2222-2222-2222-222222222401', 'ING-TELOR', 1),
    ('22222222-2222-2222-2222-222222222402', 'ING-KORNET', 30),
    ('22222222-2222-2222-2222-222222222403', 'ING-KEJU', 20)
) AS v(opt_id, ing_code, qty)
JOIN ingredients i ON i.code = v.ing_code
ON CONFLICT (modifier_option_id, ingredient_id) DO NOTHING;
