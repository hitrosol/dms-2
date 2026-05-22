BEGIN;

-- Drop triggers (before dropping functions)
DROP TRIGGER IF EXISTS trg_audit ON core_module;
DROP TRIGGER IF EXISTS trg_audit ON core_setting;
DROP TRIGGER IF EXISTS trg_audit ON core_menu;
DROP TRIGGER IF EXISTS trg_audit ON core_permission;
DROP TRIGGER IF EXISTS trg_audit ON core_group;
DROP TRIGGER IF EXISTS trg_audit ON core_user;
DROP TRIGGER IF EXISTS trg_audit ON core_partner_bank_account;
DROP TRIGGER IF EXISTS trg_audit ON core_partner;
DROP TRIGGER IF EXISTS trg_core_user_partner_kind ON core_user;

-- Drop tables (with CASCADE for those with inbound FKs)
DROP TABLE IF EXISTS core_audit_log CASCADE;
DROP TABLE IF EXISTS core_menu_permission CASCADE;
DROP TABLE IF EXISTS core_menu_group CASCADE;
DROP TABLE IF EXISTS core_menu CASCADE;
DROP TABLE IF EXISTS core_setting CASCADE;
DROP TABLE IF EXISTS core_module CASCADE;
DROP TABLE IF EXISTS core_group_permission CASCADE;
DROP TABLE IF EXISTS core_group_implication CASCADE;
DROP TABLE IF EXISTS core_user_group CASCADE;
DROP TABLE IF EXISTS core_permission CASCADE;
DROP TABLE IF EXISTS core_group CASCADE;
DROP TABLE IF EXISTS core_session CASCADE;
DROP TABLE IF EXISTS core_user CASCADE;
DROP TABLE IF EXISTS core_partner_bank_account CASCADE;
DROP TABLE IF EXISTS core_partner CASCADE;

-- Drop functions
DROP FUNCTION IF EXISTS core_user_partner_must_be_person();
DROP FUNCTION IF EXISTS set_audit_columns();

-- Drop ENUM types
DROP TYPE IF EXISTS partner_kind;

-- Drop extension
DROP EXTENSION IF EXISTS citext;

COMMIT;
