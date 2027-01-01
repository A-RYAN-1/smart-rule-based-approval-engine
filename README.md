<p align="center">
  <img src="docs/images/logo.svg" width="88" alt="ApprovalGenie logo">
</p>

<h1 align="center">Smart Rule-Based Approval Engine</h1>

<p align="center">
  Leave, expense and discount requests decided by rules the moment they are submitted.<br>
  Inside the rules: approved instantly. Outside: routed to a manager. Forgotten: auto-rejected.
</p>

<p align="center">
  <a href="https://smart-rule-based-approval-engine.vercel.app"><strong>Live demo</strong></a>
  &middot;
  <a href="#try-it-live">Demo logins</a>
  &middot;
  <a href="#architecture">Architecture</a>
  &middot;
  <a href="#run-it-locally">Run locally</a>
  &middot;
  <a href="https://smart-rule-based-approval-engine.vercel.app/api/docs">API reference</a>
</p>

<p align="center">
  <a href="https://github.com/A-RYAN-1/smart-rule-based-approval-engine/actions/workflows/ci.yml"><img src="https://github.com/A-RYAN-1/smart-rule-based-approval-engine/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/A-RYAN-1/smart-rule-based-approval-engine/actions/workflows/uptime.yml"><img src="https://github.com/A-RYAN-1/smart-rule-based-approval-engine/actions/workflows/uptime.yml/badge.svg" alt="Uptime"></a>
  <img src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white" alt="Go 1.26">
  <img src="https://img.shields.io/badge/React-18-61DAFB?logo=react&logoColor=black" alt="React 18">
  <img src="https://img.shields.io/badge/PostgreSQL-Neon-4169E1?logo=postgresql&logoColor=white" alt="PostgreSQL on Neon">
  <img src="https://img.shields.io/badge/hosted%20on-Vercel-000000?logo=vercel&logoColor=white" alt="Hosted on Vercel">
</p>

<p align="center">
  <a href="https://smart-rule-based-approval-engine.vercel.app">
    <img src="docs/images/employee-dashboard.png" width="90%" alt="Employee Home screen: leave, expense and discount balances, pending requests, holidays and recent activity">
  </a>
</p>

<p align="center"><sub>Last updated: 2027-01-01 &middot; Live in production on free tiers (Vercel and Neon)</sub></p>

---

## Contents

- [About](#about)
- [Try it live](#try-it-live)
- [Features](#features)
- [Why it exists](#why-it-exists)
- [Architecture](#architecture)
- [Engineering quality](#engineering-quality)
- [Run it locally](#run-it-locally)
- [Environment variables](#environment-variables)
- [Deployment](#deployment)
- [Status and roadmap](#status-and-roadmap)
- [Contributors](#contributors)

## About

In most companies a two-day leave request and a fifty-rupee taxi bill wait in the same queue as a
three-week holiday. This engine decides the routine ones on its own. Each request type has a rule per
employee grade (for example "auto-approve leave up to 3 days for grade 1"); a request inside its rule
is approved the moment it arrives, anything larger goes to the employee's manager, and a nightly job
rejects requests nobody decided within 7 working days. Admins change the rules, holidays and limits
from the UI, without a deploy.

It is for small teams that want approvals to be fast and predictable, and for anyone who wants to
see a rules engine, role-based access and a scheduled job working together in a small, readable
Go and React codebase.

## Try it live

Open **https://smart-rule-based-approval-engine.vercel.app** and sign in with a demo account. The
login page lists them too and fills the form for you.

| Role | Email | Password |
|---|---|---|
| Employee | `employee@company.com` | `employee-demo` |
| Manager | `manager@company.com` | `manager-demo` |
| Admin | `admin@company.com` | `admin-demo` |

Things to try in the first two minutes:

1. As the **employee**, request 2 days of leave: it comes back `AUTO_APPROVED` immediately.
2. Request 10 days: it stays `PENDING`, because grade 1 auto-approves only up to 3 days.
3. Sign in as the **manager** and approve or reject it from *Pending Approvals*, with a comment.
4. Sign in as the **admin**, raise the grade 1 leave limit in *Rules Management*, and submit the 10
   days again as the employee: now it is approved by the rule.
5. As the admin, open *Reports* to see how many requests the rules decided on their own.

These are public demo accounts with sample data. Every night the rules return to the defaults, so
whatever a visitor changes with the admin account is undone. You can also sign up as a new employee.

<table>
  <tr>
    <td width="50%"><img src="docs/images/login.png" alt="Sign-in page with the demo accounts listed"><p align="center"><sub>Sign in, with the demo accounts listed</sub></p></td>
    <td width="50%"><img src="docs/images/leave-request.png" alt="Leave page with the balance, its history of entries and the request form"><p align="center"><sub>Leave request with the live balance</sub></p></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/images/pending-approvals.png" alt="Manager's approve dialog for a 10-day leave, with the line Sent to a person: 10 days is over the limit of 3 days set by a rule"><p align="center"><sub>Manager: a request the rules sent for review, with the limit that sent it</sub></p></td>
    <td width="50%"><img src="docs/images/my-requests-decision.png" alt="Employee's request overview showing Sent to a person and the rule and limit behind it"><p align="center"><sub>Employee: why a request is pending, from the rule and limit stored when it was filed</sub></p></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/images/admin-rules.png" alt="Admin rules management with the rule drafting box above the rules"><p align="center"><sub>Admin: one rule per request type and grade, with the drafting box on top</sub></p></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/images/admin-rule-draft.png" alt="A drafted rule shown as a before and after, a Test before saving step with three typed values and their decisions, and Confirm and save and Discard buttons"><p align="center"><sub>Admin: a sentence becomes a draft (expense limit for grade 1, 5000 to 8000); Test before saving decides typed values and recent requests under the saved rule and the draft; nothing is saved until Confirm</sub></p></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/images/admin-rule-proposal.png" alt="Rules page opened from a link, with a Review a proposed change card: expense rule for Grade 2, 10000 to 12500, the test result 1 more approved, and Confirm and save and Discard buttons"><p align="center"><sub>Admin: a change proposed by an AI client through the MCP server, tested against recent requests; nothing is saved until Confirm</sub></p></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/images/admin-rule-history.png" alt="Rules page, Change history card: each entry names the admin, the rule and the limit before and after, with the time"><p align="center"><sub>Admin: who changed which limit, newest first, from the audit rows written with each rule edit</sub></p></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/images/admin-escalation.png" alt="Rules page, Escalation card: working days for leave, expense and discount requests, each 3, with a Save limits button"><p align="center"><sub>Admin: how many working days a request may wait before it also goes to the next approver</sub></p></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/images/admin-report.png" alt="Reports page, Decisions section: date range with 7, 30 and 90 day buttons and Export CSV, cards for the share approved by rules, the median wait and requests that went to a person, the busiest rules, and every request"><p align="center"><sub>Admin: what the rules decided in a date range, with the same rows as a CSV for audit</sub></p></td>
  </tr>
  <tr>
    <td colspan="2"><img src="docs/images/api-docs.png" alt="Swagger UI at /api/docs listing the 11 organisation operations: departments, designations, employees, manager moves and history, and the reporting tree"><p align="center"><sub>The API reference at /api/docs, here the organisation operations, served by the app and checked against its routes</sub></p></td>
  </tr>
</table>

## Features

- **Home screen by role**: balances with Apply buttons, my pending requests and upcoming holidays for everyone;
  an approval inbox and team away today for managers; open requests, joiners and leavers, headcount and median
  time to a decision for HR, CXO and admin. `GET /api/home` returns only the cards the role may see, and each
  card has its own empty and error state. On a phone the sidebar is a menu:

  <img src="docs/images/home-phone.png" width="260" alt="Manager Home screen on a phone">

- **Balance history**: every change to a leave balance is a ledger entry naming the request that caused it,
  written by a database trigger so no path can change a balance silently. Accrual and leave types are not built yet.
- **Three request types**: leave (working days, from and to inclusive; weekends and admin-set
  holidays are not counted), expense (amount and
  category) and discount (percentage), each with a balance per employee.
- **Rules engine**: one rule per request type and grade, stored as JSON conditions such as
  `{"max_days": 3}`, `{"max_amount": 5000}` or `{"max_percent": 10}`. Inside the limit:
  `AUTO_APPROVED`; above it: `PENDING` for the manager.
- **Approvals**: managers decide for their own reports and for requests escalated to them, admins for
  anyone, always with a comment; employees
  can cancel their own pending requests.
- **Nightly auto-reject** of requests still pending after 7 working days (weekends and admin-set
  holidays skipped), at midnight India time.
- **Escalation**: a request nobody decides within a set number of working days (0 to 6 per request type, 3 by
  default, 0 for off) also goes to the next approver up the reporting tree, once. An inactive manager is
  skipped, and the requester sees when it moved and to whom. See [docs/escalation.md](docs/escalation.md).
- **Roles**: employee, manager, HR, CXO and admin, enforced on the server from the signed session token.
  Sign-up only ever creates employees.
- **Company data separation**: every user, grade, rule, holiday, rule change and request belongs to one
  company. The session token carries the company and queries for company data are limited to it; composite
  foreign keys stop a cross-company link in the database as well. An integration test builds two companies and
  checks that one cannot read or change the other's data.
- **Organisation API**: departments, designations, the employee master and a reporting tree under `/api/org`.
  Moving someone to a new manager keeps the dated history, and a move that would make a loop is refused.
  No screens yet; see [docs/hr-foundation.md](docs/hr-foundation.md).
- **Rule drafting (optional)**: an admin types a sentence such as "auto-approve expenses under 5000 for
  grade 2"; a language model proposes one rule, which is checked against the grade limits and shown as
  a before and after. Nothing is saved until the admin confirms. Off unless `GEMINI_API_KEY` is set;
  see [docs/rule-drafting.md](docs/rule-drafting.md).
- **MCP server**: an AI client (an editor or a desktop assistant) can read the rules, pending requests and
  decisions, and try a new limit. It has no tool that saves: a change ends in a link that an admin opens, tests and
  confirms. On 24 held-out tasks asked twice, the same model was right 44 of 48 times with these five tools and 36 of
  48 with tools generated from the API document, and read 2,350 input tokens per task against 15,845 (medians,
  `gemini-3.1-flash-lite`, 2026-12-31). Setup, misses and limits are in [docs/mcp-server.md](docs/mcp-server.md).
- **Rule dry run**: before saving a draft, an admin tests it. `POST /api/admin/rules/dry-run` decides values the
  admin types and the newest 200 real requests of that type and grade under the rule saved today and under
  the draft, with the same decision function the request flow uses, and returns how many more or fewer
  would be approved by the system. It never writes; see [docs/rule-dry-run.md](docs/rule-dry-run.md).
- **Decision explanation**: every request says why it has its status: "Approved by the system: 2 days is
  within the limit of 3 days set by rule #7", or "Sent to a person: 10 days is over the limit of 3 days set by
  rule #7". The limit is stored when the request is filed, so editing a rule later does not rewrite the
  history. Shown to the employee and to the approver; see [docs/decision-explanation.md](docs/decision-explanation.md).
- **Rule change history**: every rule create, update and delete writes a row with the admin, the time and the
  rule before and after, in the same transaction as the change; a save that changes nothing writes none.
  `GET /api/admin/rules/history` (admin only, paged) feeds a Change history card at the end of the rules
  page ("largest amount: 5000 rupees to 8000 rupees"). See [docs/rule-history.md](docs/rule-history.md).
- **API reference**: Swagger UI at `/api/docs` and the OpenAPI 3 document at `/api/docs/openapi.yaml`,
  written from the handlers and the real responses (the response envelope, roles, statuses, error
  codes). A test compares the document with the registered routes in both directions, so a new route
  without an entry, or an entry without a route, fails CI.
- **Decision report**: for a date range of up to 366 days, the share of requests the rules approved by
  themselves, the median wait for the rest, the busiest rules and every request, with a CSV export of
  the same rows. `GET /api/admin/reports/decisions?from=&to=&format=csv` (admin only, at most 5000
  requests). Cancelled requests are listed but not counted. Requests decided by a person before
  2026-12-26 have no recorded decision time, so the median leaves them out and the page says how many.
- **Admin**: create, edit and disable rules; manage holidays; status and request-type reports; a user
  overview.

Default rules (from the migrations):

| Grade | Leave auto-approved up to | Expense up to | Discount up to |
|---|---|---|---|
| Grade 1 (new employees) | 3 days | 5,000 | 10% |
| Grade 2 (manager) | 5 days | 10,000 | 20% |
| Grade 3 (admin) | 10 days | 20,000 | 30% |

## Why it exists

We built it to learn how a real approval workflow is put together: business rules that admins can
change without a deploy, roles enforced on the server, and a scheduled job that has to respect
weekends and holidays. Taking it from a working prototype to a public production deploy taught the
rest: configuration that refuses to start when it is unsafe, migrations that work on an empty
database, demo data that resets itself, and tests that run a real Postgres in CI.

## Architecture

```mermaid
flowchart LR
    B["Browser<br/>React SPA"] -- "same origin /api/*<br/>httpOnly cookie" --> F
    subgraph Vercel["Vercel (Hobby, free)"]
        S["Static files<br/>Vite build"]
        F["Go Function<br/>api/index.go (Gin)"]
        C["Vercel Cron<br/>daily 18:30 UTC"]
    end
    B --> S
    C -- "CRON_SECRET" --> F
    F --> D[("PostgreSQL<br/>Neon, Singapore")]
```

How a request is decided:

```mermaid
sequenceDiagram
    actor E as Employee
    participant API as Go API
    participant R as Rules engine
    participant DB as PostgreSQL
    actor M as Manager
    E->>API: POST /api/leaves/request (2 days)
    API->>DB: balance and the rule for (leave, grade)
    API->>R: evaluate {"max_days": 3}
    R-->>API: inside the limit
    API->>DB: save AUTO_APPROVED, deduct balance (one transaction)
    API-->>E: AUTO_APPROVED
    E->>API: POST /api/leaves/request (10 days)
    R-->>API: above the limit
    API-->>E: PENDING
    M->>API: approve with a comment
    API->>DB: APPROVED, deduct balance (one transaction)
```

### Tech stack

| Layer | Technology |
|---|---|
| Backend | Go 1.26, Gin, pgx (PostgreSQL driver), JWT in an httpOnly cookie, embedded SQL migrations |
| Frontend | React 18, TypeScript, Vite, TanStack Query, React Hook Form with Zod, Tailwind CSS, shadcn/ui, Recharts |
| Database | PostgreSQL: Neon (free) in production, Docker locally |
| Hosting | Vercel Hobby: static frontend, Go Function, Vercel Cron |
| CI | GitHub Actions: Go and frontend checks with a Postgres service container; a daily uptime check |
| Toolchain | mise pins Go and Node per project (`mise.toml`) |

### Design decisions

1. **Rules are data, not code.** Each rule is a row with a JSON condition per request type and
   grade, so an admin changes a limit from the UI and the next request uses it. Trade-off: a rule is
   one numeric limit, not a general expression language; anything richer needs code.
2. **One Vercel project for everything.** The SPA, the API (as a Go Function) and the nightly job
   share one origin and one deploy, so there is no CORS to manage and the cookie is first-party, at
   no cost. Trade-off: cold starts on the first request, and Hobby cron runs at most once a day.
3. **The same app runs as a server and as a function.** `server.New` builds the router from a
   `Config`; `backend/cmd/server` wraps it in a long-lived server with an in-process cron, and
   `api/index.go` wraps it for Vercel. Trade-off: startup work (migrations, seed checks) runs on a
   function cold start too.
4. **Migrations embedded in the binary, applied on start.** A fresh database works on the first
   request, each migration in its own transaction. Trade-off: a schema change ships with a code deploy
   rather than as a separate, reviewed step.
5. **Layers with interfaces.** Handlers validate input, services hold the business rules,
   repositories run SQL. Services are unit-tested against mocks and the whole flow against a real
   Postgres. Trade-off: more boilerplate than calling SQL from handlers.

Configuration is read from environment variables in one place (`backend/config/config.go`), which
refuses to start when something required is missing or unsafe (a `JWT_SECRET` under 32 characters,
`CORS_ORIGINS=*`). Every request gets a request id, used in one log line per request; server errors
are logged with it and the client only sees a generic message.

<details>
<summary><strong>Project structure</strong></summary>

```
api/index.go                 Vercel Function entrypoint (wraps the Gin router)
vercel.json                  build, routes, cron, security headers
backend/
  cmd/server/                local server: graceful shutdown, in-process cron, `migrate up|create`
  server/                    builds the app: DB, migrations, seed, services, routes, middleware
  config/                    every environment variable, validated
  app/                       handlers and services per feature (auth, leave, expense,
                             discount, rules, holidays, reports, auto-reject, my requests)
  repositories/              SQL through pgx; repositories/migrations runs the migrations
  migrations/                SQL migrations, embedded into the binary
  seed/                      creates the seed accounts; demo logins and the demo rule reset
  pkg/                       middleware (JWT, roles), errors, responses, utils
mcp/                         MCP server over the public API, a module of its own; eval/ holds its evaluation
frontend/src/
  pages/                     dashboard, request forms, my requests, approvals, admin pages
  services/, lib/api.ts      typed API client
  hooks/, contexts/          TanStack Query hooks, auth context
```

API reference: Swagger UI at [`/api/docs`](https://smart-rule-based-approval-engine.vercel.app/api/docs)
on the demo, served from [`backend/api/swagger.yaml`](backend/api/swagger.yaml). A test fails the build when
a route and the document disagree. The Postman collection is [`backend/API.txt`](backend/API.txt).

</details>

## Engineering quality

| Area | What is in place |
|---|---|
| Tests | Go unit tests for services (with mocks), config, JWT and rule helpers; an integration test of the main flow on a real, empty Postgres (migrations, seed, sign-up, auto-approval, manager approval, role checks, cron auth, demo logins, demo rule reset, the API reference page); the OpenAPI document is validated by a parser and compared with every registered route. In all 90 Go test cases (with subtests) and 112 frontend Vitest tests, all passing on 2026-10-22 |
| CI | GitHub Actions on every push: `go vet`, `gofmt`, unit and integration tests with Postgres as a service container, `govulncheck`, frontend lint, tests and build ([ci.yml](.github/workflows/ci.yml)) |
| Uptime | A daily GitHub Actions check of the live site and its database ([uptime.yml](.github/workflows/uptime.yml)) |
| Security | Signing key from `JWT_SECRET` (32+ characters, validated); token in an httpOnly, Secure, SameSite=Lax cookie; roles checked on the server; admin and manager accounts only from the seed, never from sign-up; CORS limited to configured origins; HSTS and X-Frame-Options headers; the cron endpoint requires `CRON_SECRET` |
| Dependencies | `govulncheck`: no known vulnerabilities in reachable code. `npm audit --omit=dev`: 0 vulnerabilities (both checked 2026-12-23) |

Lighthouse 12.8.2 on the live sign-in page, measured 2026-10-19:

| | Performance | Accessibility | Best practices | SEO |
|---|---|---|---|---|
| Mobile | 97 | 100 | 100 | 100 |
| Desktop | 100 | 100 | 100 | 100 |

Mobile first paint is 1.9 s, largest paint 2.3 s, layout shift 0. Only the sign-in page is audited so far; the pages behind login are not.

Run the checks yourself:

| Command (from) | What it does |
|---|---|
| `go test ./...` (backend) | Unit tests |
| `TEST_DATABASE_URL=postgres://... go test ./server/` (backend) | Integration test of the main flow on a real, empty database |
| `go vet ./...`, `gofmt -l .` (backend) | Static checks |
| `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` (backend) | Known vulnerabilities in reachable code |
| `npm run lint`, `npm test`, `npm run build` (frontend) | ESLint, Vitest, production build |

## Run it locally

Works on Windows (Git Bash), macOS and Linux. You need Git, Docker (for PostgreSQL) and
[mise](https://mise.jdx.dev), which installs the pinned Go and Node versions (or install Go 1.26 and
Node 22 yourself).

1. **Clone and install the toolchain**
   ```bash
   git clone https://github.com/A-RYAN-1/smart-rule-based-approval-engine.git
   cd smart-rule-based-approval-engine
   mise install          # reads mise.toml: Go 1.26, Node 22
   ```

2. **Start PostgreSQL**
   ```bash
   docker run -d --name approval-pg -p 5433:5432 \
     -e POSTGRES_USER=approval -e POSTGRES_PASSWORD=approval -e POSTGRES_DB=approval_engine \
     postgres:17-alpine
   ```

3. **Configure and start the backend** (terminal 1)
   ```bash
   cd backend
   cp .env.example .env
   # edit .env: set JWT_SECRET (openssl rand -hex 32) and the two SEED_*_PASSWORD values
   mise exec -- go run ./cmd/server
   ```
   It applies the migrations, creates `admin@company.com` and `manager@company.com` with your seed
   passwords, and listens on http://localhost:8080 (`curl localhost:8080/health`).

4. **Start the frontend** (terminal 2)
   ```bash
   cd frontend
   mise exec -- npm ci
   mise exec -- npm run dev
   ```
   Open http://localhost:5173. The dev server proxies `/api` to the backend, so the frontend needs no
   configuration. Sign up as an employee, or log in as the manager or admin.

## Environment variables

Backend: `backend/.env.example` lists each one with an explanation.

| Variable | Required | What it is |
|---|---|---|
| `DATABASE_URL` | yes | PostgreSQL connection string. Separate `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_SSLMODE` are also accepted. |
| `PREVIEW_DATABASE_URL` | on Vercel previews | Database for preview deployments, which never use `DATABASE_URL`. A preview does not start without it. |
| `JWT_SECRET` | yes | Signs login tokens; at least 32 characters, secret. |
| `SEED_ADMIN_PASSWORD`, `SEED_MANAGER_PASSWORD` | for approvals | Passwords for the built-in admin and manager, created on first start. |
| `SEED_EMPLOYEE_PASSWORD` | no | Password for a built-in `employee@company.com`, created on first start. |
| `DEMO_MODE` | no (default `false`) | `true` publishes the seed logins on the login page and resets the rules on each cron run. Only for a public demo: the seed passwords become public. |
| `COOKIE_SECURE` | no (default `true`) | `false` only for local http. |
| `CORS_ORIGINS` | no | Extra browser origins allowed to call the API, comma-separated. Empty means same-origin only. |
| `CRON_SECRET` | on Vercel | Protects `/api/cron/auto-reject`; Vercel Cron sends it automatically. |
| `GIN_MODE` | no (default `release`) | `release` or `debug`. |
| `PORT` | no (default `8080`) | Port of the local server. |
| `RUN_CRON` | no (default `true`) | Run the nightly job inside the local server. |
| `GEMINI_API_KEY` | no | Turns on rule drafting (free Gemini key). Empty switches the feature off and hides the box. |
| `GEMINI_MODEL` | no (default `gemini-3.5-flash-lite`) | Model used for drafting. |
| `RULE_DRAFT_DAILY_LIMIT` | no (default `100`) | Model calls allowed per UTC day per server instance; `0` switches drafting off. |

Frontend (`frontend/.env.example`): `VITE_API_URL`, empty by default, so the app calls `/api` on its
own origin.

Never commit a real `.env`; only the `.example` files are tracked.

## Deployment

Everything runs on Vercel's free Hobby plan as one project: the Vite build is served as static files,
`api/index.go` is a Go Function serving every `/api/*` route, Vercel Cron calls the auto-reject job
daily at 18:30 UTC (midnight India time), and the database is Neon's free plan through the Vercel
Marketplace. `vercel.json` holds the build, routes, cron and security headers. Pushes to `main`
deploy automatically.

To host your own copy:

1. Import the repository in Vercel (root directory: the repository root; `vercel.json` sets the rest).
2. Add the Neon integration (Storage tab); it sets `DATABASE_URL`.
3. Set `JWT_SECRET`, `CRON_SECRET`, `SEED_ADMIN_PASSWORD` and `SEED_MANAGER_PASSWORD` under Settings,
   Environment Variables (plus `SEED_EMPLOYEE_PASSWORD` and `DEMO_MODE=true` for a public demo like
   this one).
4. Deploy. The first request applies the migrations and creates the seed accounts.
5. For preview deployments, set `PREVIEW_DATABASE_URL` (Preview environment) to a separate database, such
   as a Neon branch. A preview never uses `DATABASE_URL`, because starting it applies its migrations.

The same backend also runs anywhere a Go binary can (`go build ./cmd/server`): it reads `PORT` and
runs the nightly job in-process.

## Status and roadmap

**Reached:** runs locally from a fresh clone (checked 2026-10-13) and is live in production since
2026-10-13, with CI, a daily uptime check, demo accounts and the security fixes above.

**Known limitations**

- Companies cannot sign up on their own yet: self sign-up joins the one default company. The organisation
  features are API only.
- Deactivating an employee stops new sign-ins, but a session already open lasts until its token expires, at
  most 24 hours.
- Rule drafting scored 49 of 50 on a 50-sentence set written by one author (2026-11-09, prompt v2); that
  shows the approach works, not a production accuracy figure. It uses a free model tier with a daily cap,
  so it can answer "limit reached" on a busy day.
- The MCP server runs on the user's machine with one admin account; a hosted one would need OAuth. Text planted in a
  request could not change data, but in 2 of 11 such runs the model proposed the planted limit, so the admin must read
  a proposal before confirming it.
- The dry run replays the newest 200 requests of a grade as they were asked, so it shows what the rule
  would have decided then; it does not model balances, overlap or approver rules, and a grade with no
  history shows only the typed values.
- The history records edits made through the API only. The public demo's daily reset rewrites the default
  rules directly and clears the history with them (checked live 2026-12-06: two edits and an identical
  save left two rows). The card shows the newest 20 entries; it has no export and no undo.
- Rules have no unique index on request type and grade, so two admins creating the same rule at the same
  moment could leave two rows; the create path locks the existing rule but cannot lock one that is not there yet.
- Nobody is notified of an escalation yet: the request appears in the next approver's list. It happens once;
  further levels come with approval chains. The steps are tested on Postgres in CI with a moving clock; on the
  live demo the limits and lists were checked on 2026-12-25, but no request there has been old enough to escalate.
- Requests made before 2026-10-22 keep the calendar-day count they were applied with.
- Requests filed before 2026-11-21 have no stored limit, so their explanation names the rule and says the limit
  was not recorded (checked on the demo, 2026-11-21). The explanation is on the requester's own lists and
  the combined pending list; the per-type pending lists do not carry it.
- Lighthouse covers the sign-in page only. Of the pages behind login, only the rules page has been checked for
  accessibility (axe on the live site, 2027-01-01: one finding, a skipped heading level).
- The API reference describes status codes and field names from the handlers and the demo's real
  responses (2026-11-13), not generated examples. The three `/my` list routes always return the first
  10 rows; use `/api/my-requests?type=` for paging. Swagger UI loads its script and styles from
  jsDelivr (pinned version, integrity hashes), so `/api/docs` needs internet access.
- The first request after a quiet period waits for a function cold start.

**Planned**

- [ ] Screens for the organisation data
- [ ] Audit the other pages behind login for accessibility and performance

## Contributors

Built by [Ankita Advitot](https://github.com/Ankita-Advitot) and
[Aryan Deshmukh](https://github.com/A-RYAN-1).

- **Ankita Advitot**: most of the Go backend: the rules engine, request and approval services,
  repositories, the auto-reject job and the API.
- **Aryan Deshmukh**: the React frontend, the deployment, and the production pass (secure
  configuration, migrations that work on a fresh install, tests and CI, the single Vercel deploy, demo
  accounts).
