-- Stale request escalation (SR-F7). A request nobody decides within a number of
-- working days also goes to the next approver up the reporting tree, once.

-- One row per company and type that differs from the default in the code. 0 turns it off.
-- The top is 6: a request is rejected by the system on working day 7.
CREATE TABLE escalation_limits (
    company_id BIGINT NOT NULL REFERENCES companies(id),
    request_type request_type_enum NOT NULL,
    working_days SMALLINT NOT NULL CHECK (working_days BETWEEN 0 AND 6),
    PRIMARY KEY (company_id, request_type)
);

-- The record of each escalation. The unique key is what makes it happen only once.
CREATE TABLE request_escalations (
    id BIGSERIAL PRIMARY KEY,
    company_id BIGINT NOT NULL REFERENCES companies(id),
    request_type request_type_enum NOT NULL,
    request_id BIGINT NOT NULL,
    from_approver_id BIGINT,
    to_approver_id BIGINT, -- null: nobody above can decide it, so it is left to the admins
    after_days SMALLINT NOT NULL,
    escalated_at TIMESTAMPTZ NOT NULL,
    FOREIGN KEY (from_approver_id, company_id) REFERENCES users (id, company_id),
    FOREIGN KEY (to_approver_id, company_id) REFERENCES users (id, company_id),
    UNIQUE (request_type, request_id)
);
CREATE INDEX request_escalations_to_idx ON request_escalations (to_approver_id, request_type);
