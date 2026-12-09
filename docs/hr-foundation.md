# HR foundation: companies, organisation and the reporting tree

The first step from an approval engine to a small-company HR core (SR-F9). Every row of company data
now belongs to one company, and the organisation (departments, designations, employee master,
reporting tree) is managed through `/api/org`.

## Companies and isolation

- `companies` holds one row per customer. `users`, `grades`, `rules`, `holidays`, `rule_changes`
  and the three request tables carry a `company_id`.
- The token carries `company_id`. The auth middleware puts it on the request context and every
  repository reads it from there (`utils.CompanyFrom`), so each query is limited to the caller's company.
  A request without a company matches no rows.
- The database backs the code. Composite foreign keys such as `(grade_id, company_id)` and
  `(employee_id, company_id)` make a user on another company's grade, or a request for another company's
  employee, impossible to store.
- The nightly auto-reject runs once per company, so holidays and requests are never mixed.
- Existing data moved to one default company in the migration. Self sign-up joins that company until
  companies can onboard themselves (SR-F25).
- A token issued before this change has no company and is refused: sign in again.

## Roles

`EMPLOYEE`, `MANAGER`, `ADMIN` as before, plus `HR` and `CXO`.

| Route | Employee | Manager | HR | CXO | Admin |
|---|---|---|---|---|---|
| list departments, designations | yes | yes | yes | yes | yes |
| add department, designation | no | no | yes | no | yes |
| list employees | no | direct reports | all | all | all |
| read one employee | self | self and direct reports | all | all | all |
| create or update employee, move manager | no | no | yes | no | yes |
| create an `ADMIN`, `HR` or `CXO` account | no | no | no | no | yes |
| reporting tree, manager history | no | no | yes | yes | yes |

An id outside the caller's view answers 404, the same as a missing row, so ids cannot be probed.

## The reporting tree

- A person with no manager is the top of the tree.
- `PUT /api/org/employees/{id}/manager` takes `manager_id` (or null) and `effective_from`. It refuses
  the employee as their own manager (422), a manager who would end up under the employee (409, a
  loop), an inactive manager (422), a date in the future or before the current assignment began (422).
  Repeating the same move changes nothing.
- Moves lock the company's tree for the length of the transaction, so two simultaneous moves cannot
  together make a loop.
- History is append-only: a move closes the open record and opens the next
  (`GET .../manager-history`).
- Deactivating an employee with active direct reports is refused (409): move them first. A deactivated
  employee cannot sign in (the answer is the same as a wrong password). A token issued before the
  deactivation stays valid until it expires, at most 24 hours.

## Not in this step

Home dashboard (SR-F10), leave policy as rules (SR-F11), attendance (SR-F12), approval chains with
delegation (SR-F13). The screens for the organisation API come with the Home dashboard.

## Verification

`server/tenant_integration_test.go` builds a second company in SQL and checks every list and every
by-id change from the other company, then the role matrix and the tree edge cases. It runs in CI against
Postgres.
