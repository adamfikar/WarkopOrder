-- WarkopOrder POS & Inventory System
-- Migration 000005: Add DEVELOPER (Superadmin) Role & Exclusive Management Permission

ALTER TABLE roles DROP CONSTRAINT IF EXISTS roles_code_check;
ALTER TABLE roles ADD CONSTRAINT roles_code_check CHECK (code IN ('DEVELOPER', 'OWNER', 'CASHIER', 'KITCHEN'));

INSERT INTO roles (code, name, description) VALUES
    ('DEVELOPER', 'Developer / Superadmin', 'Akses penuh seluruh sistem termasuk manajemen akun staf, menu baru, meja/QR, dan master bahan baku')
ON CONFLICT (code) DO NOTHING;

INSERT INTO permissions (code, description) VALUES
    ('dev.manage', 'Akses eksklusif Developer Superadmin untuk manajemen struktural sistem')
ON CONFLICT (code) DO NOTHING;

-- Grant ALL permissions to DEVELOPER
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p WHERE r.code = 'DEVELOPER'
ON CONFLICT DO NOTHING;
