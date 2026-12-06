# Rule change history

Every create, update and delete of a rule leaves one row in `rule_changes`, so an admin can answer
who loosened a limit, when, and from what to what.

## What is stored

| Column | Meaning |
|---|---|
| `rule_id`, `request_type`, `grade_id` | The rule the change touched. `rule_id` has no foreign key, so the history of a deleted rule stays. |
| `change_type` | `CREATED`, `UPDATED` or `DELETED`. |
| `before`, `after` | The rule (type, grade, action, active, condition) as JSON before and after. `before` is null for a new rule, `after` is null for a deleted one. |
| `changed_by`, `changed_at` | The admin and the time. `changed_by` is cleared if that account is removed. |

The row is written in the same transaction as the rule change and the rule is locked first, so the
two succeed or fail together and a second admin's edit cannot slip in between the snapshot and the
write. Saving a rule that changes nothing writes no row. Saving the drafted rule over an existing
one (the drafting box uses the create endpoint) is recorded as `UPDATED`.

## API

`GET /api/admin/rules/history?limit=20&offset=0` (admin only), newest first. `limit` is 1 to 100.
Employees and managers get 403. See `/api/docs`.

## Screen

The rules page ends with a Change history card: the admin, the verb, the rule, the time and one
line per field that changed (for example "largest amount: 5000 rupees to 8000 rupees").

## Limits

- Only edits made through the API are recorded. The daily demo reset of the public deployment
  rewrites the default rules directly and clears the history with them, so it never shows edits
  that no longer apply.
- The list shows the newest 20; the endpoint pages further back.
- No export and no undo: the history is read-only.
