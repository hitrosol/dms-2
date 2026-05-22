INSERT INTO core_group (code, name, description, is_system) VALUES
('core.superadmin', 'Super Administrator', 'Bypass semua permission check', TRUE),
('core.admin',      'Administrator',       'Akses penuh ke core management', TRUE),
('core.user',       'Authenticated User',  'Pengguna terotentikasi (default)', TRUE);

INSERT INTO core_group_implication (group_id, implied_group_id)
SELECT a.id, u.id FROM core_group a, core_group u
WHERE a.code='core.admin' AND u.code='core.user';
