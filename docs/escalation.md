# Escalation of stale requests

A request that nobody decides should not wait for one person who is away. After a set number of
working days it also goes to the next approver up the reporting tree.

## Rules

- The limit is per company and request type, 0 to 6 working days, 3 by default. 0 turns it off.
- Days are counted like the automatic rejection: Monday to Friday without the company's holidays, and
  the day the request was filed is day 1. On day 7 the system rejects a request, so 6 is the highest
  useful limit.
- The next approver is the first active person above the requester's manager who may decide the
  request: a manager or an admin for an employee's request, an admin for a manager's. When there is
  none, the request is left to the administrators, who see every pending request anyway.
- The first approver can still decide it. Whoever decides first wins; the second gets a 400.
- A request is escalated once. More levels belong to approval chains (planned).

## Where it runs

The nightly job (`/api/cron/auto-reject`, midnight India time) rejects expired requests first, then
escalates the ones still waiting. Running it again changes nothing: a unique key on the request keeps
one record. If either half fails, the endpoint answers 500, so the failure shows in the host's cron log.

## Data

`escalation_limits` holds a row only where a company changed the default. `request_escalations` records
who had the request, who got it, after how many days and when.

## API

- `GET` and `PUT /api/admin/escalation-limits` (admin only), all three limits together.
- Pending lists and a person's own lists carry `escalation` (`escalated_at`, `to`, `text`) on a request
  that was escalated.

## Verification

`server/escalation_integration_test.go` runs in CI against Postgres. It moves a clock over a holiday and
past the limit, skips an inactive manager, checks who sees the request, repeats the job, approves as
the second approver, and lets the nightly job reject an expired request.

## Limits of this version

- Nobody is notified; the request appears in the next approver's list (notifications are planned).
- If the reporting tree changes afterwards, an escalated request stays with the person it went to.
