-- Audit trail of rule edits: one row per create, update or delete, with the rule
-- as it was before and after. rule_id has no foreign key so a deleted rule keeps
-- its history; changed_by is cleared if the admin account is ever removed.
CREATE TABLE rule_changes (
    id BIGSERIAL PRIMARY KEY,
    rule_id BIGINT NOT NULL,
    request_type TEXT NOT NULL,
    grade_id BIGINT NOT NULL,
    change_type TEXT NOT NULL CHECK (change_type IN ('CREATED', 'UPDATED', 'DELETED')),
    before JSONB,
    after JSONB,
    changed_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    changed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX rule_changes_changed_at_idx ON rule_changes (changed_at DESC, id DESC);
