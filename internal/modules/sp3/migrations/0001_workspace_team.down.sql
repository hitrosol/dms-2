BEGIN;

DROP TABLE IF EXISTS sp3_workspace_role_assignment;
DROP TABLE IF EXISTS sp3_team_member;
DROP TABLE IF EXISTS sp3_workspace_member;
DROP TABLE IF EXISTS sp3_team;
DROP TABLE IF EXISTS sp3_workspace;
DROP TYPE IF EXISTS sp3_principal_type;
DROP TYPE IF EXISTS sp3_workspace_role;

COMMIT;
