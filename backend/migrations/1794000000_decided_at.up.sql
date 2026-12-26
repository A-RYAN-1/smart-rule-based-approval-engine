-- When a request was decided (SR-F8). A trigger records it, so every path that
-- decides a request (rules at submission, a manager, an admin, the nightly job)
-- is covered without each one having to remember.
ALTER TABLE leave_requests    ADD COLUMN decided_at TIMESTAMP;
ALTER TABLE expense_requests  ADD COLUMN decided_at TIMESTAMP;
ALTER TABLE discount_requests ADD COLUMN decided_at TIMESTAMP;

-- A rule approves at submission, so that time is known for old rows too. When
-- people and the nightly job decided older requests was never stored.
UPDATE leave_requests    SET decided_at = created_at WHERE status = 'AUTO_APPROVED';
UPDATE expense_requests  SET decided_at = created_at WHERE status = 'AUTO_APPROVED';
UPDATE discount_requests SET decided_at = created_at WHERE status = 'AUTO_APPROVED';

CREATE FUNCTION set_decided_at() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.decided_at IS NULL AND NEW.status::text IN ('AUTO_APPROVED', 'APPROVED', 'REJECTED', 'AUTO_REJECTED') THEN
        NEW.decided_at := LOCALTIMESTAMP;
    END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER leave_requests_decided_at BEFORE INSERT OR UPDATE OF status ON leave_requests
    FOR EACH ROW EXECUTE FUNCTION set_decided_at();
CREATE TRIGGER expense_requests_decided_at BEFORE INSERT OR UPDATE OF status ON expense_requests
    FOR EACH ROW EXECUTE FUNCTION set_decided_at();
CREATE TRIGGER discount_requests_decided_at BEFORE INSERT OR UPDATE OF status ON discount_requests
    FOR EACH ROW EXECUTE FUNCTION set_decided_at();
