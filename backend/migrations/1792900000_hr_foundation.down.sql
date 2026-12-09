-- The HR and CXO enum values stay: Postgres cannot remove an enum value.
DROP TABLE IF EXISTS employee_manager_history;
ALTER TABLE leave_requests    DROP COLUMN IF EXISTS company_id;
ALTER TABLE expense_requests  DROP COLUMN IF EXISTS company_id;
ALTER TABLE discount_requests DROP COLUMN IF EXISTS company_id;
ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_designation_company_fk,
    DROP CONSTRAINT IF EXISTS users_department_company_fk,
    DROP CONSTRAINT IF EXISTS users_exit_after_join,
    DROP CONSTRAINT IF EXISTS users_manager_company_fk,
    DROP CONSTRAINT IF EXISTS users_grade_company_fk;
DROP INDEX IF EXISTS users_company_code_key;
ALTER TABLE users
    DROP COLUMN IF EXISTS employee_code,
    DROP COLUMN IF EXISTS department_id,
    DROP COLUMN IF EXISTS designation_id,
    DROP COLUMN IF EXISTS joined_on,
    DROP COLUMN IF EXISTS exit_on,
    DROP COLUMN IF EXISTS status;
DROP TABLE IF EXISTS designations;
DROP TABLE IF EXISTS departments;
ALTER TABLE rules DROP CONSTRAINT IF EXISTS rules_grade_company_fk;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_id_company_key;
ALTER TABLE grades DROP CONSTRAINT IF EXISTS grades_id_company_key;
ALTER TABLE holidays DROP CONSTRAINT IF EXISTS holidays_company_date_key;
ALTER TABLE holidays ADD CONSTRAINT holidays_holiday_date_key UNIQUE (holiday_date);
ALTER TABLE grades DROP CONSTRAINT IF EXISTS grades_company_name_key;
ALTER TABLE grades ADD CONSTRAINT grades_name_key UNIQUE (name);
DROP INDEX IF EXISTS rule_changes_company_idx;
ALTER TABLE rule_changes DROP COLUMN IF EXISTS company_id;
ALTER TABLE holidays DROP COLUMN IF EXISTS company_id;
ALTER TABLE rules DROP COLUMN IF EXISTS company_id;
ALTER TABLE users DROP COLUMN IF EXISTS company_id;
ALTER TABLE grades DROP COLUMN IF EXISTS company_id;
DROP TABLE IF EXISTS companies;
