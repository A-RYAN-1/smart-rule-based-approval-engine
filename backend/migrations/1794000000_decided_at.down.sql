DROP TRIGGER leave_requests_decided_at ON leave_requests;
DROP TRIGGER expense_requests_decided_at ON expense_requests;
DROP TRIGGER discount_requests_decided_at ON discount_requests;
DROP FUNCTION set_decided_at();
ALTER TABLE leave_requests    DROP COLUMN decided_at;
ALTER TABLE expense_requests  DROP COLUMN decided_at;
ALTER TABLE discount_requests DROP COLUMN decided_at;
