-- Rollback Migration 000005
DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE code = 'DEVELOPER');
DELETE FROM permissions WHERE code = 'dev.manage';
DELETE FROM user_profiles WHERE role_id IN (SELECT id FROM roles WHERE code = 'DEVELOPER');
DELETE FROM roles WHERE code = 'DEVELOPER';
ALTER TABLE roles DROP CONSTRAINT IF EXISTS roles_code_check;
ALTER TABLE roles ADD CONSTRAINT roles_code_check CHECK (code IN ('OWNER', 'CASHIER', 'KITCHEN'));
