-- SR-F11 slice 1: the leave balance is explained by a ledger. Every change to
-- leaves.remaining_count writes one entry, whatever made it (a request, a job, a
-- script), so the entries of a person always add up to their balance.
CREATE TABLE leave_ledger (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    delta INTEGER NOT NULL,
    balance_after INTEGER NOT NULL,
    kind VARCHAR(20) NOT NULL CHECK (kind IN ('OPENING', 'ALLOCATION', 'TAKEN', 'RETURNED')),
    leave_request_id BIGINT REFERENCES leave_requests(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX leave_ledger_user_idx ON leave_ledger (user_id, id DESC);

INSERT INTO leave_ledger (user_id, delta, balance_after, kind)
SELECT user_id, remaining_count, remaining_count, 'OPENING' FROM leaves;

-- Deferred to commit: an approval moves the balance before it updates the
-- request, so only then is the request that caused the change visible. It is
-- linked only when this transaction wrote exactly one request of the person.
CREATE FUNCTION record_leave_ledger() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    change INTEGER;
    entry_kind VARCHAR(20);
    request BIGINT;
BEGIN
    IF TG_OP = 'INSERT' THEN
        change := NEW.remaining_count;
        entry_kind := 'ALLOCATION';
    ELSE
        change := NEW.remaining_count - OLD.remaining_count;
        IF change = 0 THEN
            RETURN NULL;
        END IF;
        entry_kind := CASE WHEN change < 0 THEN 'TAKEN' ELSE 'RETURNED' END;
        SELECT CASE WHEN count(*) = 1 THEN min(id) END INTO request FROM leave_requests
        WHERE employee_id = NEW.user_id
          AND xmin = (pg_current_xact_id()::text::bigint % 4294967296)::text::xid;
    END IF;
    INSERT INTO leave_ledger (user_id, delta, balance_after, kind, leave_request_id)
    VALUES (NEW.user_id, change, NEW.remaining_count, entry_kind, request);
    RETURN NULL;
END $$;

CREATE CONSTRAINT TRIGGER leaves_ledger
AFTER INSERT OR UPDATE ON leaves
DEFERRABLE INITIALLY DEFERRED
FOR EACH ROW EXECUTE FUNCTION record_leave_ledger();
