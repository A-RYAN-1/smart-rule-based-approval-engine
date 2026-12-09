-- HR foundation (SR-F9 slice A): companies, org structure, and a company id on
-- every table that holds a company's own data. Existing rows move to one default
-- company. Composite foreign keys make a cross-company link impossible in the
-- database itself, not only in the handlers.

CREATE TABLE companies (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(150) NOT NULL,
    slug VARCHAR(60) NOT NULL UNIQUE,
    timezone VARCHAR(60) NOT NULL DEFAULT 'Asia/Kolkata',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO companies (name, slug) VALUES ('Default Company', 'default');

ALTER TABLE grades        ADD COLUMN company_id BIGINT REFERENCES companies(id);
ALTER TABLE users         ADD COLUMN company_id BIGINT REFERENCES companies(id);
ALTER TABLE rules         ADD COLUMN company_id BIGINT REFERENCES companies(id);
ALTER TABLE holidays      ADD COLUMN company_id BIGINT REFERENCES companies(id);
ALTER TABLE rule_changes  ADD COLUMN company_id BIGINT REFERENCES companies(id);

UPDATE grades       SET company_id = (SELECT id FROM companies WHERE slug = 'default');
UPDATE users        SET company_id = (SELECT id FROM companies WHERE slug = 'default');
UPDATE rules        SET company_id = (SELECT id FROM companies WHERE slug = 'default');
UPDATE holidays     SET company_id = (SELECT id FROM companies WHERE slug = 'default');
UPDATE rule_changes SET company_id = (SELECT id FROM companies WHERE slug = 'default');

ALTER TABLE grades       ALTER COLUMN company_id SET NOT NULL;
ALTER TABLE users        ALTER COLUMN company_id SET NOT NULL;
ALTER TABLE rules        ALTER COLUMN company_id SET NOT NULL;
ALTER TABLE holidays     ALTER COLUMN company_id SET NOT NULL;
ALTER TABLE rule_changes ALTER COLUMN company_id SET NOT NULL;

-- Names and dates are unique inside one company, not across all of them.
ALTER TABLE grades   DROP CONSTRAINT grades_name_key;
ALTER TABLE grades   ADD CONSTRAINT grades_company_name_key UNIQUE (company_id, name);
ALTER TABLE holidays DROP CONSTRAINT holidays_holiday_date_key;
ALTER TABLE holidays ADD CONSTRAINT holidays_company_date_key UNIQUE (company_id, holiday_date);

-- Targets for composite foreign keys.
ALTER TABLE grades ADD CONSTRAINT grades_id_company_key UNIQUE (id, company_id);
ALTER TABLE users  ADD CONSTRAINT users_id_company_key  UNIQUE (id, company_id);

ALTER TABLE users ADD CONSTRAINT users_grade_company_fk
    FOREIGN KEY (grade_id, company_id) REFERENCES grades (id, company_id);
ALTER TABLE users ADD CONSTRAINT users_manager_company_fk
    FOREIGN KEY (manager_id, company_id) REFERENCES users (id, company_id);
ALTER TABLE rules ADD CONSTRAINT rules_grade_company_fk
    FOREIGN KEY (grade_id, company_id) REFERENCES grades (id, company_id);

-- The three request tables carry the company too, so every read and write can be
-- filtered by it directly and a request can never point at another company's user.
ALTER TABLE leave_requests    ADD COLUMN company_id BIGINT;
ALTER TABLE expense_requests  ADD COLUMN company_id BIGINT;
ALTER TABLE discount_requests ADD COLUMN company_id BIGINT;
UPDATE leave_requests    r SET company_id = u.company_id FROM users u WHERE u.id = r.employee_id;
UPDATE expense_requests  r SET company_id = u.company_id FROM users u WHERE u.id = r.employee_id;
UPDATE discount_requests r SET company_id = u.company_id FROM users u WHERE u.id = r.employee_id;
ALTER TABLE leave_requests    ALTER COLUMN company_id SET NOT NULL;
ALTER TABLE expense_requests  ALTER COLUMN company_id SET NOT NULL;
ALTER TABLE discount_requests ALTER COLUMN company_id SET NOT NULL;
ALTER TABLE leave_requests    ADD CONSTRAINT leave_requests_employee_company_fk
    FOREIGN KEY (employee_id, company_id) REFERENCES users (id, company_id);
ALTER TABLE expense_requests  ADD CONSTRAINT expense_requests_employee_company_fk
    FOREIGN KEY (employee_id, company_id) REFERENCES users (id, company_id);
ALTER TABLE discount_requests ADD CONSTRAINT discount_requests_employee_company_fk
    FOREIGN KEY (employee_id, company_id) REFERENCES users (id, company_id);
CREATE INDEX leave_requests_company_status_idx    ON leave_requests (company_id, status);
CREATE INDEX expense_requests_company_status_idx  ON expense_requests (company_id, status);
CREATE INDEX discount_requests_company_status_idx ON discount_requests (company_id, status);

CREATE INDEX users_company_idx        ON users (company_id);
CREATE INDEX rules_company_idx        ON rules (company_id);
CREATE INDEX holidays_company_idx     ON holidays (company_id);
CREATE INDEX rule_changes_company_idx ON rule_changes (company_id, changed_at DESC);

CREATE TABLE departments (
    id BIGSERIAL PRIMARY KEY,
    company_id BIGINT NOT NULL REFERENCES companies(id),
    name VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, name),
    UNIQUE (id, company_id)
);

CREATE TABLE designations (
    id BIGSERIAL PRIMARY KEY,
    company_id BIGINT NOT NULL REFERENCES companies(id),
    name VARCHAR(100) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (company_id, name),
    UNIQUE (id, company_id)
);

-- Employee master fields on the user row.
ALTER TABLE users
    ADD COLUMN employee_code VARCHAR(30),
    ADD COLUMN department_id BIGINT,
    ADD COLUMN designation_id BIGINT,
    ADD COLUMN joined_on DATE,
    ADD COLUMN exit_on DATE,
    ADD COLUMN status VARCHAR(10) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'INACTIVE'));

UPDATE users SET joined_on = created_at::date WHERE joined_on IS NULL;

ALTER TABLE users ADD CONSTRAINT users_exit_after_join CHECK (exit_on IS NULL OR joined_on IS NULL OR exit_on >= joined_on);
ALTER TABLE users ADD CONSTRAINT users_department_company_fk
    FOREIGN KEY (department_id, company_id) REFERENCES departments (id, company_id);
ALTER TABLE users ADD CONSTRAINT users_designation_company_fk
    FOREIGN KEY (designation_id, company_id) REFERENCES designations (id, company_id);
CREATE UNIQUE INDEX users_company_code_key ON users (company_id, employee_code) WHERE employee_code IS NOT NULL;

-- New roles. They are not used in this file: a new enum value is usable only after commit.
ALTER TYPE user_role ADD VALUE IF NOT EXISTS 'HR';
ALTER TYPE user_role ADD VALUE IF NOT EXISTS 'CXO';

-- Who reported to whom, and from when. The open row (effective_to IS NULL) is the
-- current manager; a move closes it and opens the next, so history is never edited.
CREATE TABLE employee_manager_history (
    id BIGSERIAL PRIMARY KEY,
    company_id BIGINT NOT NULL REFERENCES companies(id),
    employee_id BIGINT NOT NULL,
    manager_id BIGINT,
    effective_from DATE NOT NULL,
    effective_to DATE,
    changed_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    FOREIGN KEY (employee_id, company_id) REFERENCES users (id, company_id),
    FOREIGN KEY (manager_id, company_id) REFERENCES users (id, company_id),
    CHECK (effective_to IS NULL OR effective_to >= effective_from),
    CHECK (manager_id IS NULL OR manager_id <> employee_id)
);
CREATE UNIQUE INDEX employee_manager_open_key ON employee_manager_history (employee_id) WHERE effective_to IS NULL;
CREATE INDEX employee_manager_company_idx ON employee_manager_history (company_id, employee_id);

INSERT INTO employee_manager_history (company_id, employee_id, manager_id, effective_from)
SELECT company_id, id, manager_id, COALESCE(joined_on, created_at::date) FROM users;
