# G4S CRM — current status and work plan

**Last updated:** 2026-12-26
**Current phase:** meeting fixes and durable quotation price history deployed to the client test droplet from `feature/opportunity-flow` at `3fa811d`. The December screenshot changes are on the same branch and wait for the owner to deploy them (migration 21). [Test-server runbook](docs/TEST_SERVER_DEPLOY.md). Live-data decisions and production release gates remain.
**Release state:** not ready for production.
**Primary objective:** make customers → opportunities → quotes → contracts work end to end, then finish remaining modules and deploy to the owner's server.
**Detailed findings:** [docs/CRM_REVIEW.md](docs/CRM_REVIEW.md).
**Current API coverage:** [docs/API_COVERAGE.md](docs/API_COVERAGE.md); [189-route inventory](docs/API_ENDPOINTS.md).

## Current task — eight requested screen changes (2026-12-26)

**DONE; pushed to `feature/opportunity-flow`; deployed to the test server on 2026-12-26 at `7e7d33e`.** The owner's screenshots named the tasks; the owner chose the behaviour marked *(owner)*.

- **Notification bell** in the header: quotes to approve/send, expired or expiring quotes, orders to approve or late, low stock, won jobs without a manager or past target, contracts to activate or expiring. `GET /notifications` counts only what the user may act on; each alert opens the list already filtered.
- **Quotations list:** Columns menu chooses what to display, remembered per browser; Quote # always shows.
- **Fixed project price list** *(owner)*: a price book can name one project. Only that project's quotes (and its contract quotes) can use it, and its prices and line discounts are locked in the quote. The API applies the prices on every save.
- **Won and approved quotes** *(owner)*: an accepted quote can be revised. The accepted version stays the sale, in the history and in all totals, until the new version is accepted; stock holds and orders then move to it. A revision that cuts a line below what is already held or ordered is refused.
- **Quote builder:** Hide summary and Hide details widen the items table; totals stay in one line.
- **Import:** every visible sheet of a workbook is reviewed together with a Sheet column, per-sheet tick boxes and column mapping. Our own template still reads Products only.
- **Kits** *(owner)*: named sets of items and quantities inside a price book. Adding one to a quote adds a heading and one line per item at the book's prices.
- **Vendor code:** suggested from the name, unique whatever its case, and shown beside supplier names in Procurement and in the import.
- Migration **000021** required. Rehearsed on a local copy of an older database: applied once, repeated safely, quotes unchanged.
- **PASS:** full PostgreSQL/race suite **172.9s**, **37 frontend tests**, production build/type checking, Go vet, whitespace. Every changed screen was checked in the browser on a throwaway database, and the bell at phone width.
- **Smoke test PASS (browser, throwaway database):** all 18 pages as administrator and as sales executive. Normal flow by click: customer → opportunity → quote → submit → approve → send → accept → PDF → purchase order → approve → order → receive → contract. Quote v2 was accepted while v1 had goods on order: the order and stock followed it, and a cut below the ordered quantity was refused. Dispatch and completing a delivery were covered by the API tests, not by click.
- **Older defects found and fixed in the smoke test:** the builder total could differ from the saved quote and PDF by 0.01; Products showed an error and no products to users without manufacturer access (sales); the Delivery counters and filters had no layout.
- **Known limits:** the quote-level discount is still allowed with a fixed list; an existing contract keeps its original value after a revised sale; the quotations list labels USD quotes as SAR (existing issue, not changed).
- **Live check PASS (2026-12-26, read-only, administrator):** all 18 pages open without errors, the eight changes are present, PDF export works. Saving steps were not run live.
- **Products loading fix, live at `5de372e` and checked there:** the page says it is loading, or that loading failed with a Try again button, instead of showing an empty catalogue. Checked in the browser for slow, failed, retried and empty loads.
- **Faster lists, live at `a567aae` and measured there:** Products shows all 935 rows in 1.3 to 1.6 s (eight visits), from 3.3 to 5.3 s before. Two changes: `allPages` fetches the first page, then the rest four at a time; and nginx compresses for visitors behind a proxy (the owner's MikroTik adds a `Via` header, for which nginx skips gzip by default), so the list is 267 KB instead of 2,010 KB.
- **Timing note:** visits in the first minutes after each deployment took 4 to 7 s, then settled. The cause is not proven; the build running on the same small server is likely. Wait a few minutes before timing.
- **Open:** the test server has no HTTPS, so sign-ins travel unencrypted, including through that proxy.

## Previous task — quotation price history and lifecycle review (2026-11-13)

**DONE locally — implementation, automated/lifecycle checks and requested visual follow-up completed.** [Price history and review report](docs/QUOTATION_PRICE_HISTORY.md).

- **19 November deployment preparation:** reran the full PostgreSQL/race suite (integration package **77.579s**), **31 frontend tests**, production build/type checking, Go vet and whitespace checks: all passed. The owner ran the deployment on the droplet. The pre-migration database and upload backups succeeded, all four containers reported healthy, the API returned ready and the frontend returned ok. A browser sign-in on the deployed site is still unverified.
- Owner confirmed **Accepted quotation = sale**. Added accepted-sale history for this customer and other accessible customers, plus a separate per-user comparison permission.
- Migration **000020** preserves supplier offer snapshots across edits/deletion and records quotation acceptance time; older acceptance dates are explicitly estimated. Existing overwritten supplier prices cannot be recovered.
- Builder history now separates customer sales and supplier offers; reusing net prices accounts for both discounts and pinned currency rates without changing cost. Customer records default to accepted sales; products expose retained supplier offer history.
- Fixed quote catalog/Quick-add overflow, narrow info layout, long description usability, keyboard-accessible table scrolling and hidden-column subtotal alignment.
- **PASS:** full PostgreSQL/race suite **160.999s**, **31 frontend tests**, production build/type checking, Go vet and whitespace checks. Existing file-parser bundle warning remains.
- **Browser lifecycle PASS:** return-to-draft, resubmit, approve, send, decline, revise, resubmit, approve, send, accept → **QT-2026-0001 v3**, preserving cost SAR 225 and sell price SAR 375. Dark history dialog and empty state reviewed; real exported PDF rendered and visually checked.
- **API comparison fixtures PASS:** this customer's SAR 375; other customer's USD 85.50 after discounts; supplier offer archive retains SAR 225 and SAR 230.
- **Visual follow-up PASS:** populated history and both Use price sources in Chrome; saved cost SAR 240 / price SAR 320.63 confirmed in Safari. Light/dark, supplier revisions, dark dropdown options, resized/zoomed narrow layout, modal body scrolling and keyboard access to the offscreen Use price action reviewed. Fixed overlapping catalog manufacturer/price/stock labels and hidden history button; rechecked narrow light and desktop dark. Production build/type checking passed again after the CSS fix. Native browser resizing/zoom was used; touch-device behavior was not tested.
- Isolated future review quote: **http://127.0.0.1:5184/quotes/2a1ec6cf-0660-4683-b115-85a91f8d51ba/builder**. Local fixture IDs and PDF under ignored `crm-api/tmp/meeting-review/`. No live data, deployment, commit or push changed.
- **Next:** review the local batch and remaining meeting-scope gaps documented below before deployment.

## Previous task — meeting fixes (2026-11-13)

**PARTIAL meeting scope; implemented batch verified locally and uncommitted.** [Full item-by-item report and permission boundaries](docs/MEETING_FIXES.md).

- Customer Contacts/Sites column actions, editable linked contacts and immediate counts.
- Supplier quotations and attachments linked to customer quotations/projects; product Project prices with provenance; immutable saved unit costs, editable selling price/margin, customer quote-price history and book-only new item selection.
- Per-user quotation capability overrides, API enforcement/redaction, multiple team memberships, team-scoped quotation access and team-lead/admin approval. A leader also needs approval permission. Manufacturer → Category only, as confirmed by the owner.
- Normalized vendor duplicate prevention, readable dark select menus/scrollbars, saved builder-column customization, product-form close guards and visible-page exchange-rate refresh.
- Migration **000019** required before the new API. Preserves primary-team memberships and backfills leaders; no live database changed.
- **Verification PASS:** disposable PostgreSQL/race suite **151.104s**, response policy tests, **30 frontend tests**, production build/type checks, `go vet ./...`, and `git diff --check`. Existing file-parser bundle-size warning remains (about 509 kB minified); build succeeds.
- **Browser PASS (fresh isolated data):** contact count 1 → 2; fixed cost SAR 225 with margin 40% → selling price SAR 375; save; dark dropdown; submit → approve → revise to **QT-2026-0001 v2**, preserving prices. Screenshots shown in conversation.
- **Still open:** unassigned quotes retain legacy role-based approvals; team scheduling/time conflicts need rules; browser-process crash not reproduced; general form-field customization beyond builder columns is not implemented; client's catalog classifications and Wael's follow-ups remain. Automatic FX refresh is page-driven with a daily-rate provider, not a background live feed.
- Review frontend **http://127.0.0.1:5184**, isolated API **http://127.0.0.1:18089** / database container `g4s-crm-meeting-review`. Temporary credentials and fixture IDs are ignored under `crm-api/tmp/meeting-review/`. Existing local `.claude/` and `outputs/` preserved.
- **Next:** review the local batch, assign quotation teams and user capabilities for client testing, then follow the existing deployment runbook when deployment is requested.

## Previous task — hardening for the client test server (2026-10-15)

**DONE and committed:**
- **Dependencies:**
  - Go modules upgraded (`pgx` 5.9.2, `x/net` 0.60, `x/text` 0.42, `quic-go` 0.59.1) on Go 1.26.9, including the API Docker image. `govulncheck`: 0 reachable vulnerabilities (was 8).
  - `npm audit fix`: 0 vulnerabilities (was 4).
- **Sign-in limits:** failed logins are limited per account and address (5 per 15 minutes), per account (20) and per address (50); the response is 429 with Retry-After. Forwarded client addresses are trusted only from private and loopback proxies.
- **Production guards:** the API refuses to start in production with a default, `change-me` or short refresh secret, a default database password, or `*` as an allowed origin. Compose requires `DB_PASSWORD` and `JWT_REFRESH_SECRET`. CORS is now closed by default (`CORS_ALLOWED_ORIGINS`); it previously allowed every origin.
- **nginx:** security headers were missing on the app's own pages and static files, because each location that set its own header dropped them. A shared snippet now sends them everywhere, adding a Content-Security-Policy and Permissions-Policy. Verified on a real nginx container: no CSP violations on the main screens.
- **Header:** global search across customers, opportunities, quotes and products, limited to what the user may read (Ctrl/⌘K). The non-functional notification bell and its permanent unread dot were removed.
- **Test banner:** an optional "Test environment" label on every page (`ENVIRONMENT_LABEL`).
- **Delivery:** Fulfilment reports dispatched quantities. Marking a delivery Completed while lines are undispatched asks for confirmation; this is a warning, not a block.
- **Backups:** `scripts/backup.sh` (database plus uploaded documents, verified, 14-day retention) and `scripts/restore.sh` (typed confirmation). Both were tested on a throwaway stack.
- **Docs:** [test-server runbook](docs/TEST_SERVER_DEPLOY.md). Catalog gap sheet `outputs/catalog-details-to-complete-20261015.xlsx` (30 products) for the client to complete.

- **Manufacturers in product entry (added later the same day):**
  - The product import workbook is generated by `GET /products/import-template` from the live catalog. The Manufacturer column is a drop-down of current manufacturers (name, or code when names collide), and Category is a drop-down of the chosen manufacturer's categories. A hidden Lists sheet feeds them; LibreOffice confirmed the category formula. Typing a new name only warns.
  - The import review lists new manufacturers and categories and, for users allowed to create them (admin, procurement manager), adds them in one step. Others are told whom to ask. Ambiguous names must use the manufacturer code. Import stays blocked until all names resolve.
  - The product form offers "+ Add new manufacturer…" and "+ Add new category…" inline, with duplicate checks and auto-suggested unique codes.
  - Verified in the browser on the live copy: a duplicate was caught, a manufacturer and category were created inline, and an import of three rows, including a new manufacturer and categories, bound every product correctly. The test records were then removed. Backend integration test for the template; 4 new frontend tests (28 total).

- **Categories and price books (same day, later):**
  - Products has a **Categories** tab: list categories by manufacturer with product counts, add several at once, rename and delete. Delete is blocked while products use a category.
  - The API refuses duplicate category names within a manufacturer (409). Live data has none.
  - In the import template, Category lists all categories while Manufacturer is blank (checked in LibreOffice).
  - Price book save failed when the customer was set to "None", because an empty string was sent as `customerId` and returned 400. It now sends no value.
  - Blank names and customer-specific books without a customer show a message instead of failing silently; the API also requires the customer.
  - The catalog search list opens on focus and closes on blur or Escape, instead of staying open.

- **Quotes and purchase orders (same day, later):**
  - Choosing an opportunity that already has a quote opens that quote, by the one-quote-per-opportunity rule, so the new-quote price-book step was skipped and quotes created without a book could never get one.
  - The builder now has a Price book selector: the customer's eligible books, with an optional reprice of existing lines. The API accepts `priceBookId` on builder save (absent keeps it, null clears it, ineligible gets 400).
  - The new-quote dialog can create an opportunity when the customer has none. Quotes still cannot skip the opportunity: every quote belongs to one opportunity or one contract.
  - Purchase orders show their creation date (list column) and creator (details).

- **Quote numbers bound to the opportunity (owner decision):**
  - Opportunities are numbered OPP-YYYY-NNNN, and the job's quote shares the digits (QT-2026-0034, with versions v1, v2…). Quotes raised inside a contract count up under it (QT-CNT-2026-0003-01). Opportunities are searchable by number.
  - Migration 000018 numbers existing opportunities by creation date and renumbers their quotes. It updates stock-hold references and marks a clashing deleted quote "-deleted". On the live copy QT-2026-0005/0006 became 0004/0005 and all PO links held.
  - The quote number-and-version uniqueness rule now ignores deleted quotes, so a job can be re-quoted after its draft is deleted.
  - The number is shown on the opportunity page, the opportunity cards, Quotes, the new-quote dialog, the builder (which links to the opportunity), Delivery and search.

**Still needs owner input:**
- Which quote op2 keeps (QT-2026-0002 or QT-2026-0004).
- The vendor for "in".
- Manufacturer and category for 29 products.
- Server host and domain for HTTPS.
- VAT/FX and approval policy sign-off.
- Supplier credits and refunds remain out of scope.

## Previous task — role-based business acceptance

**DONE locally (2026-10-07):** fresh API fixtures and a separate-role browser cycle through accepted quote, existing-stock hold, shortfall PO, partial/damaged receipts, return/replacement, dispatch, active contract and completed delivery. [Report](docs/BUSINESS_ACCEPTANCE.md) and [reconciled final state](docs/business-acceptance-20261007.json).

- Fixed operational accepted-job access, warehouse receiving/returns, role-aware procurement controls/loading, and sales-dashboard data exposure to purchasing/warehouse users.
- Receiving now uses a validated form. Hold planner selects available units by default; shortage rows remain visible for purchasing. Fixed stale stock detail totals, history lookups, missing expiry display and false stock-ready message.
- Browser: **5 cameras + 2 recorders dispatched**, 5 fulfilled holds, 3 received POs, 4 GRs, one returned damaged unit, active **CNT-2026-0001 / SAR 1,092.50**, delivery **Completed**. Both stocks and remaining demand reconcile to zero.
- Verification: full PostgreSQL/race suite **PASS (132.381s)**; **24 frontend tests PASS**; checked build, Go vet and whitespace checks **PASS**.
- Fresh isolated `business_uat` environment (since stopped) used ports 5179/18109; accounts in ignored `crm-api/tmp/business-uat/LOGIN.txt`. No live records reset/migrated. This batch was committed on 2026-10-14.
- Native Excel file-picker check still requires extension file access/manual verification; exact populated workbook parser and paste import have passed. Whole-project release and owner policy signoff are separate from this functional-cycle acceptance.

## Previous task — full-cycle acceptance and bulk product template

**DONE locally (2026-10-07):** customer → manual/imported products → opportunity → accepted quote → existing-stock holds + shortfall purchase → partial/damaged receipt → return/replacement → dispatch → contract/delivery. [Full-cycle report and workbook instructions](docs/FULL_CYCLE_ACCEPTANCE.md).

- Full disposable-PostgreSQL suite **PASS** (79.266s, race detector), including the continuous API scenario, mixed-currency imports, rollback, re-import, FX history, local currency normalization and category preservation. The scenario dispatches 5 cameras + 2 recorders and reconciles both stocks to zero.
- **23 frontend tests PASS**, production build/type checks **PASS**, `go vet` and whitespace checks **PASS**. Workbook rendered/verified; populated copy passed through the real XLSX parser.
- Fillable workbook (now generated live by the API; see the 2026-10-15 entry), available from Products → Import from vendor file. Per-row vendor/manufacturer/category/currency/FX, column mapping, lead-time fix and cost preview implemented. Unknown classifications require existing masters; file-level landing percentages/margin remain shared defaults.
- Browser **PASS**: customer creation, manual product create/edit, template download, mixed-row paste import, mapping, missing-FX blocking, lead-time persistence. Fixed local manual pricing (SAR 200 preview previously saved as SAR 230) and valid category being cleared on edit. Local preview/save now agree. Chrome file-picker automation was blocked by extension file access; native upload UI remains to recheck after that setting is enabled.
- Temporary API/frontend and `g4s_cycle_20261007` test clone removed. No live records, migrations, deployments, commits or pushes were changed by this acceptance run. Whole-project release gates remain open.

## Start here each work session

1. Read this file and the findings linked to the next task.
2. Inspect current changes and preserve existing work. Git baseline now exists; compare changes against the baseline commit before substantive work.
3. Mark one bounded task `IN_PROGRESS`; record assumptions and dependencies.
4. Implement and run the task's acceptance checks. An existing screen or endpoint is not completion.
5. Update this file with actual results, files changed, remaining issues and the next action. Mark `DONE` only with evidence. Keep review findings as historical context rather than silently rewriting them as fixed.

Status values: `TODO`, `IN_PROGRESS`, `PARTIAL` (implemented subset; see remaining acceptance gaps), `BLOCKED` (name the dependency), `DONE`, `DEFERRED` (record the decision). Review recommendations are not completion; the implementation notes below distinguish finished fixes from partially addressed tasks.

## Confirmed direction and open decisions

| Decision | State |
|---|---|
| First working delivery | **Confirmed by owner:** sales flow: customers → opportunities → quotes → contracts. |
| Deployment | **Confirmed by owner:** a server; not limited to the old local-server assumption. |
| Preserve frontend direction | Working approach: keep existing visual design and improve behavior/table usability. |
| Single company | Current model/old plan assumption; no multitenancy implementation or requirement confirmed. |
| Server/provider/domain/access model | Open; required before deployment configuration is finalized. |
| Roles/data visibility/approval policy | Open; current RBAC is a starting point, not an approved policy. |
| Currency/tax/rounding | Existing SAR/15% defaults observed; business confirmation needed. |
| Existing real data and launch date | Unknown. Do not assume a production DB is empty. |

## Historical baseline — before implementation

| Area | State |
|---|---|
| Frontend | 17 view files; extensive UI; many local sample datasets and local-only mutations. |
| Frontend checked build | **FAIL** — 51 TypeScript diagnostics in 7 files. |
| Frontend bundle only | PASS; parser chunk 845.47 kB / 265.38 kB gzip warning. |
| Backend | Go API compiles; `go vet ./...` passes; no Go test files. |
| Database | 36 tables; initial migration applied successfully to isolated PostgreSQL 16. |
| Core sales creation | **FAIL** — valid opportunity, quote and contract create requests returned 500. |
| Authorization | **FAIL** — sales executive could directly approve a draft through generic PATCH. |
| Session reload | **FAIL** — `/auth/me` omits names required by frontend. |
| Customer table | **FAIL** — empty contacts/sites omitted by API cause render exception. |
| Validation | **FAIL** — required validation tag ignored by existing binding helper. |
| Number rollover | **FAIL** — prior-year sequence causes duplicate primary key error. |
| Mobile | **FAIL** — 390 px viewport retains desktop sidebar; document width 1686 px. |
| npm audit | 13 affected-package entries; reachability triage pending. |
| Production installation/restore/load testing | Not verified. |

Logs and reproduction details: [review evidence](docs/review-evidence/README.md). Go compilation success is not a passing integration test suite.

## Delivery milestones

| Milestone | Objective | Exit gate | State |
|---|---|---|---|
| M0 — Review | Establish actual implementation state and organized plan | Evidence, prioritized findings and status file exist | **DONE** |
| M1 — Reliable foundation | Checked builds, isolated setup, validation, safe updates, stable session/DTO contracts | Clean install; no approval bypass; refresh/customer smoke tests pass | IN_PROGRESS |
| M2 — Customers and opportunities | Persist customers/sites/contacts and real opportunities/assignees | Cross-session CRUD, pagination/search and stage tests pass | PARTIAL |
| M3 — Quotes | API-backed catalog/list/builder with authoritative calculations, approvals and revisions | Save/reload/send/accept flow and role/concurrency tests pass | PARTIAL |
| M4 — Contracts and sales reporting | Convert accepted revision to contract; lifecycle, files and truthful dashboard | Full sales journey passes with database persistence and audit trail | PARTIAL |
| M5 — Remaining modules | Procurement, inventory, projects, teams, recurring/price-book depth | Each workflow passes its own functional and integrity gates | PARTIAL |
| M6 — Server release | Harden, deploy and prove operations | TLS, migrations, backup+restore, monitoring and rollback verified | TODO |

M6 can follow M4 only if the owner chooses a sales-only first release and incomplete modules are explicitly disabled. Otherwise M5 must complete first. Sales-only release scope has not yet been confirmed; priority alone does not remove modules from scope.

## Ordered work backlog

| Task | Milestone | Concrete deliverable / acceptance | Findings | State |
|---|---|---|---|---|
| T01 | M1 | Establish Git baseline/root ignore rules and reproducible local environment; configurable ports that do not collide with other projects | R18, R24 | DONE |
| T02 | M1 | Fix 51 type diagnostics without disabling strict checks; use checked build in Docker/CI | R01 | DONE |
| T03 | M1 | Correct validation helper and nested field validation; consistent error/rows-affected handling; whitelist sort keys | R07–R09 | IN_PROGRESS |
| T04 | M1 | Remove generic status/approval/total updates; test each role against bypasses | R06, R11 | PARTIAL |
| T05 | M1 | Real migration runner + first-admin bootstrap + reference data; match Go toolchain; verify clean startup/readiness | R18 | PARTIAL |
| T06 | M1 | Shared user/collection DTOs; safe `/auth/me`; bounded refresh, session policy, logout reset and role-aware UI | R04, R05, R16 | PARTIAL |
| T07 | M1 | Add test/CI structure; preserve reproduced failures as regression cases; triage and update dependencies | R19, R24 | PARTIAL |
| T08 | M2 | Customer CRUD plus site/contact UI/API; optional CR handling; relationship/primary-contact constraints; visible errors | R03, R05, R14, R20 | PARTIAL |
| T09 | M2 | Opportunity request mapping, live customer/user lookups, owners/services/dates/costs, stage events and validation | R02, R03, R11 | PARTIAL |
| T10 | M2 | Shared server-driven list query pattern with total/page/filter/sort; lookup endpoints and 60-record tests | R08, R20 | PARTIAL |
| T11 | M3 | Agree quote row/revision/decimal/FX DTO and add migration; resolve price-book/service representations | R10, R14 | PARTIAL |
| T12 | M3 | Persist the catalog subset required for quotes: manufacturer/category/product/service costing and eligible pricing | R02, R03, R10 | PARTIAL |
| T13 | M3 | Replace quote list/builder mocks; load by ID; atomic header+line save; reload and second-user persistence | R02, R03, R05, R09 | PARTIAL |
| T14 | M3 | Server calculations and threshold policy; approval/rejection/send/accept/decline; immutable revision and stale-edit checks | R06, R10, R11 | PARTIAL |
| T15 | M3 | Fix yearly number generation; test rollover and concurrency; remove frontend number assignment | R15 | PARTIAL |
| T16 | M3 | Safe, accurate customer print/export; dirty-state/pending-save feedback; permission-controlled costs | R10, R17, R23 | PARTIAL |
| T17 | M4 | Accepted quote → contract conversion once; dates/value snapshot; activate/terminate/renew with history and transactions | R03, R09–R11 | PARTIAL |
| T18 | M4 | Real document upload/download/version/link behavior with limits and contained paths | R17 | PARTIAL |
| T19 | M4 | Real dashboard activity/quotes/expiry and defined currency/date/metric semantics | R02, R22 | PARTIAL |
| T20 | M4 | Fix mobile shell, common dialogs/form labels/keyboard access, table columns/actions and public login layout | R20, R21, R23 | PARTIAL |
| T21 | M5 | PO/SQ item editing, acceptance, approvals/conversion and partial goods receipts; correct update/delete routes | R09, R13 | PARTIAL |
| T22 | M5 | Stock receipt/reserve/release/fulfill/transfer/adjustment with concurrency, availability and movement reconciliation | R12, R14 | PARTIAL |
| T23 | M5 | Complete projects, teams/user management, price books, FX history and recurring service behavior | R02, R10, R11, R14 | PARTIAL |
| T24 | M6 | Server runbook/configuration/TLS/secrets/networking/readiness/logging; repeatable deploy and rollback | R16, R18, R24 | TODO |
| T25 | M6 | Full regression/UAT, role tests, migration upgrade/rollback, backup+upload restore and realistic load checks | All relevant findings | PARTIAL — fresh-data role cycle passed; operational release checks remain |

Dependencies: T03/T04 protect all mutations. T05 enables repeatable environments. T06 precedes live UI integration. T11 precedes T13/T14. T17 requires an accepted persisted quote revision. T21/T22 depend on agreed catalog/stock contracts. T24/T25 require actual server details. Work on those independent foundations need not wait for optional design decisions.

## Active closeout batch — 2026-10-07

**Code fixes DONE locally; catalog cleanup PARTIAL — T21/T22 remain PARTIAL overall.** [Full closeout and flow report](docs/PROCUREMENT_CLOSEOUT.md).

- Inventory job holds retain accepted quote-line IDs and calculate remaining demand across warehouses; manual holds remain separate.
- Server enforces combined active/fulfilled holds plus outstanding POs, including drafts, on direct orders, edits, supplier-quote conversion and submission/ordering. Concurrent hold/order regression passes; legacy unlinked job orders cannot bypass the limit.
- Damaged receipts now persist pending returns and linked replacement draft POs. Partial damage records exact good/damaged quantities. Return dispatch records reference/time/audit; replacements still require normal approval. Historical damage gets a pending return without speculative retrospective orders.
- Inventory uses real manufacturer/category relations, with “Not assigned” for missing catalog fields. Receipt unit prices show the actual PO currency.
- alfanar catalog alias normalized and supplier options deduplicated. `in` is traced to `NSI- Prod` / `ZGT- Card printing.xlsx`; original data preserved pending vendor identification, excluded from suggestions and rejected in new writes. 29 of 98 live products still need manufacturer/category assignments.
- **Evidence:** full PostgreSQL integration suite with race detector PASS; 22 frontend tests PASS; checked build and Go vet PASS. Migrations 16–17 applied twice successfully to a separate clone. Browser verified classifications, persisted linked hold, pending → returned workflow, USD labeling and one alfanar option. See report for limits.
- **Release:** new migration files 16–17; changes uncommitted/unmerged. Live data inspected read-only, no live migration/deployment. `op2` still has both empty quote drafts; owner choice remains required.

## In progress — opportunity-centred flow, updated 2026-10-07

**Backend and frontend DONE and committed on `feature/opportunity-flow`; not merged, not migrated, not deployed.** The opportunity becomes the project, each opportunity has one quote with retained versions, contracts hold quotes, sites and fulfilment links are recorded, and customer quotes are SAR/USD with a pinned rate. Migrations 000008–000015 are written but **not applied to the live database**. Do not deploy the backend without the frontend. Full detail, defaults taken and next steps: [docs/OPPORTUNITY_FLOW_PROGRESS.md](docs/OPPORTUNITY_FLOW_PROGRESS.md).

- **Tested on live data (2026-09-29):** the live database was dumped (read-only) and restored into a separate container, migrated, and run through customer → sites → opportunity → quote versions → win → procurement (supplier quote, direct PO, stock PO from catalog SKUs) → USD receipts → holds → issue → delivery → contract. 18/18 checks pass; backend integration tests and frontend tests/build pass.
- **Procurement fixes (committed):**
  - The PO wizard pulls a won job's remaining lines, prices them from supplier quotes or product vendor prices, searches the whole catalog, offers catalog vendors as suppliers, and supports currencies other than SAR.
  - Good receipts for a job are held for it automatically; fulfilment counts only held stock and reports damaged units separately.
  - Supplier quote → PO keeps the job link.
  - Migration 000015 backfills the opportunity on existing POs and supplier quotes.
- **Blocker for the live migration:** opportunity *op2* has two quotes, QT-2026-0002 (22 Sep) and QT-2026-0004 (29 Sep), both empty drafts. Migration 11 stops until the owner picks one and the other is deleted. Back up the live database before migrating.
- **September 29 open issues:** the hold linkage, quantity caps, damaged-receipt follow-up and Inventory display defects are addressed by the October 7 batch above. Vendor identity and missing classifications remain open; alfanar deduplication is implemented locally.
- **Completed in the full-cycle batch:** per-row manufacturer, category, vendor and currency/FX import, column mapping, existing-master matching and a fillable Excel template. 29 of 98 live products still need their actual manufacturer/category assigned; the template does not guess historical data.

Also shipped since 2026-09-17 (committed): dashboard redesign, nginx upload/timeout fix, Saudi catalog seed with rentals and live FX refresh, catalog visible in builder/price books, vendor-file product import, server-side PDF table extraction, supplier quote/PO customer links and record attachments, multipart upload fix.

## Latest batch — quote PDF appendices, 2026-09-17

**DONE locally:** quote Documents tab selects/uploads PDF, PNG/JPG, DOC/DOCX and XLS/XLSX; labels/reordering persist with pinned versions. Server-generated PDF includes quotation, appendix index/page ranges, full document pages, version labels, bookmarks and continuous page numbers. Revisions retain selections and approved/submitted quotes remain immutable. [Usage, API, setup and evidence](docs/QUOTE_PDF_APPENDICES.md).

- New migration 000005 applied locally; one new authenticated PDF route (180 routes total).
- Checks: 27 PostgreSQL integration groups with race detector; five renderer tests including real Office conversion, crop preservation/form fields, encrypted/corrupt failure; 14 frontend tests; checked build and Go vet pass.
- Browser selection → reorder/relabel → save/reload → mixed PDF download verified. Native chooser blocked by extension setting; multipart upload checked through API. Desktop/mobile and 13-page PDF visually inspected; reviewer fixes exclude generic CRM notes and preserve source crop.
- Local QA quote `QT-2026-0002` and four `QA` documents retained. Docker build remains unverified after two Docker Hub metadata timeouts. Local runtime is working; no production deployment or push.

## Active batch — 2026-09-17

**DONE for items 2, 3 and 4 at the scope below.** Customer contacts/sites are **DEFERRED by owner**. Existing backend role grants are unchanged.

- **User administration/profile:** create/edit/team assignment/deactivate/reactivate/reset password, last-admin and team-leader protections, personal profile/password forms. Backend permissions drive navigation/routes and changed workflow controls. Refresh sessions are revoked on password changes; access tokens retain their documented expiry behavior.
- **Sales acceptance:** separate sales executive/manager integration sessions complete customer → opportunity → service quote → rejection/resubmission/approval → sent/accepted → contract conversion/activation. Includes stale/immutable edits, denied privileged actions, totals, idempotency and audit access. Conversion now uses a date form. [Acceptance evidence and manual UAT](docs/SALES_ACCEPTANCE.md).
- **Supporting controls:** service-catalog CRUD/active state; document history, original/current downloads, replacement upload, metadata and record link/unlink; reservation fulfillment with dispatch reason and warehouse reorder levels. Document-link search considers all pages before filtering.
- **Checks:** 26 PostgreSQL integration scenario groups with race detector; 14 frontend tests; checked build and Go vet pass. Browser checked user/service editors, profile, dialog Escape, account-menu Space, mobile drawer and 390px page width. Independent review disposition: **ship** at this bounded code/screenshot scope; all named fixes resolved.
- **Limits:** no production deployment or business-policy sign-off; full role/module browser mutation UAT remains. Parser chunk warning remains. Design detector launcher lacked execute permission; browser evidence and independent review used. No schema migration or production data changes in this batch.

## Earlier API/frontend integration batch — 2026-09-16

**Historical batch state: DONE for the implementation and checks below. Remaining-work statements here are superseded by the September 17 batch above. Overall modules remain PARTIAL.** The [coverage matrix](docs/API_COVERAGE.md) is the current source for implemented behavior versus unfinished UI and release work.

- **Sales:** live opportunities/customer/user lookups; actual quotation list/catalog; atomic full builder saves, saved row order/false flags, authoritative rounded totals, stale-edit protection, revisions and lifecycle actions. Browser verified save/reload → submit → approve → sent → accepted. Submitted inputs are disabled. Accepted quotes convert once to a dated contract with amount/currency snapshot; activation, termination and renewal persist.
- **Relationships/catalog:** typed writes for manufacturers/categories, products/vendors/history/files, service catalog, price-book headers/mixed entries, recurring component costing, teams/membership/users and project managers. Site/contact APIs enforce parent ownership and primary-contact consistency; their edit UI remains open.
- **Inventory/procurement:** corrected PO/SQ PATCH/delete routing and real line persistence; approval/ordering/SQ conversion, partial receipts, stock valuation, transfer/adjustment/reserve/release/fulfill. Concurrency tests confirm no over-reservation; foreign-currency receipt test confirms SAR landed value. Generated document numbers come from the server.
- **Documents/reporting:** actual uploads, authenticated downloads, version snapshots and validated entity links; truthful dashboard collections/activity. Basic document UI connected; advanced versions/link controls remain open. Dashboard accepted-value sums are SAR-only and labeled accordingly.
- **API contracts:** added/updated missing routes and presentation DTOs, safe empty arrays and editable-field adapters. Locally filtered tables load all pages; full server-driven table pagination is still required for scale. Added migrations 000003/000004 and applied locally; no production database changed.
- **Verified checks:** 22 PostgreSQL integration scenario groups with race detector; 13 frontend tests; checked production build and Go vet pass. Parser bundle size warning remains. See coverage document for exact verification limits.
- **Local QA records:** the clearly named `API Browser Verification` customer and its accepted `QT-2026-0001` quote (SAR 230) remain available to inspect the tested flow; these are verification data, not real business records.
- **Local access:** development database, API and frontend remain running. URL `http://localhost:5174`; administrator `admin@crm.local`. Password supplied directly to the owner and retained only in ignored `.env.local-login` (mode 0600), not in tracked documentation. This account exists in local development only.

### Next active work

Review the fresh accepted cycle and verified local changes. Finish **T16** export accuracy/unsaved-edit protection and remaining release checks. For existing-data launch, resolve the op2 duplicate quote, identify the incomplete vendor and classify the imported products; no live cleanup was inferred from permission to use fresh test data. Confirm permissions/approval and money/FX policy plus server/provider/domain/access details before deployment. Back up and rehearse migrations, restore and rollback, then release API/frontend together. Contacts/sites UI expansion remains deferred; basic API creation passed. [Business acceptance](docs/BUSINESS_ACCEPTANCE.md) records current evidence and [sales UAT](docs/SALES_ACCEPTANCE.md) retains wider scope. This batch is local and has not been pushed or deployed.

## Earlier foundation batch — historical evidence, 2026-09-16

- **T01 DONE:** local Git baseline and ignores; `compose.dev.yml`, `scripts/dev-api.sh`, configurable loopback ports, isolated test PostgreSQL with automatic cleanup. Clean local migration/startup verified. See [local development guide](docs/LOCAL_DEVELOPMENT.md).
- **T02 DONE:** all 51 original diagnostics repaired without weakening strict checks. Full `npm run build` passes. Docker now runs the checked build. Procurement DTO adapters and item/history helpers replace untyped collection assumptions.
- **T03 PARTIAL:** `validate` tags are active, nested quote/receipt validation is enabled, all paginated sort input is allowlisted, strict quote/customer/contract/PO requests added. Other handlers still require typed mutation DTOs, nested validation and consistent DB error handling.
- **T04 PARTIAL:** quote generic PATCH cannot change status/approval/totals; quote create/edit/recalculate/transitions are transactional and serialize on the quote row. PO status cannot approve/receive directly and ordering requires approval. Contract PATCH cannot activate or rewrite protected fields. Full lifecycle/audit/relationship review of other modules remains.
- **T05 PARTIAL:** embedded transactional/checksummed migration runner, first-admin bootstrap, database readiness and matching Go Docker toolchain implemented. Fresh migrations run twice successfully; bootstrap refuses a second active administrator. Existing-schema adoption, reference catalog/FX data, full server configuration and restore/rollback remain.
- **T06 PARTIAL:** `/auth/me` returns the complete current user; middleware checks current role and active status; refresh rotation is one-use under concurrency; password changes revoke refresh sessions. Frontend refresh is bounded/coordinated and logout reloads all stores. Customer empty collections serialize as arrays. Role-aware navigation, consistent DTOs across other modules and final server session policy remain. Existing access tokens survive logout/password change until expiry; disabled users are rejected immediately.
- **T07 PARTIAL:** PostgreSQL integration suite with race detection, 9 frontend session/import tests and GitHub Actions checks added. Compatible npm dependency updates plus official SheetJS 0.20.3 distribution reduce the audit from 13 affected packages to **zero reported vulnerabilities** ([audit result](docs/foundation-npm-audit.json)). XLS/XLSX imports with spacer columns now retain correct values; PDF parsing loads on demand. Hosted CI and a separate Go vulnerability scan have not run.
- **T08 PARTIAL:** multiple customers without CR now work; header edits map camelCase correctly, validate fields and preserve related arrays; read-only fields are rejected. Site/contact CRUD, relationship/primary-contact rules, visible errors and server-driven pagination remain.
- **T15 PARTIAL:** sequence rollover updates the existing name-keyed row atomically; 24 concurrent allocations and prior-year rollover verified. Missing/future-year sequences fail explicitly. Frontend mock quote/PO number generators still exist and must be removed when those screens are integrated.
- **T17 PARTIAL:** contract creation now persists customer/start/end dates and checks date order; generic updates are limited to editable draft fields. Accepted-quote conversion, transactional renewal, lifecycle rules and history remain.
- **T20 PARTIAL:** public login no longer renders the authenticated application shell. Mobile shell, form/dialog accessibility and table UX remain.

### Verification

- Frontend session/import tests: **9 passing**; checked production build: **PASS**, zero TypeScript errors. Parser chunk reduced from 845.47 kB to 507.96 kB; the size warning remains.
- PostgreSQL integration tests: **12 scenarios PASS with Go race detector**, including validation, empty collections/optional CR, customer editing, atomic quote creation, all nine roles attempting approval bypass, PO ordering prerequisites, contract create mapping, immediate role/deactivation checks, concurrent refresh, sequence rollover/concurrency and migration readiness/checksum checks.
- Both Docker images: **build PASS**, including checked frontend compilation. No production deployment was performed.
- `go vet ./...`: **PASS**. Ordinary `go test ./...` skips database integration unless `CRM_TEST_DATABASE_URL` is supplied; `make test-integration` always supplies a disposable database.
- Browser: login → create customer with blank CR → reload → retained profile and customer row with zero contacts/sites → edit customer → logout verified against local PostgreSQL. Public login checked at 390 px with no horizontal overflow; the authenticated mobile shell remains open work.
- This does **not** establish end-to-end sales completion. Opportunity creation, mock quote editor/list, contract conversion and remaining modules are still release blockers.

### Earlier implementation order — superseded by current API coverage

1. Finish typed mutation/relationship/error handling (T03/T04) and role/DTO and remaining verification gaps (T06/T07).
2. Finish real customers/sites/contacts and opportunity lookups/persistence/pagination (T08–T10).
3. Design the quote row/revision/decimal contract (T11) before wiring the full builder (T12–T16).
4. Complete accepted quote → contract and reporting; then remaining modules and server release gates.

Business rules and existing-data status were requested from the owner during implementation; no answer is assumed. Existing SAR/15%/approval-threshold values remain provisional.

## Definition of done for any module

- Visible data comes from the API; no unlabelled production demo records remain.
- Create/edit/archive survive reload and appear in a separate session.
- Valid/invalid/empty/not-found/forbidden/server-error cases produce accurate feedback.
- Relationships, validation, transactions, permissions and lifecycle rules are enforced on the server.
- List search/filter/sort/page work across the entire dataset; metrics reconcile independently of page size.
- Supported monetary/date/quantity rules are consistent in DB, API, UI and exports.
- Keyboard/responsive behavior works on the agreed devices; no new console or type errors.
- Tests target real business failures and relevant concurrency; checked builds pass.
- Documentation and this status file record evidence and remaining limits.

## First sales-release acceptance scenario

Using separate sales and manager accounts: create a customer with site/contact → create an assigned opportunity → create a quote using real catalog items → save/reload → change quantities/discounts → validate totals → submit → approve as manager → mark sent with a frozen revision → accept with recorded evidence → convert once to a contract → activate with valid dates → verify dashboard/audit/document links.

Repeat with invalid relationships, a low-margin quote, unauthorized approval, expired session, stale simultaneous edit, failed line write, and duplicate conversion request. Validate the policy for rejection/revision and contract renewal. No production claim until this scenario is repeatable on a fresh database and a migrated dataset.

## Session log

### 2026-09-16 — baseline review complete

- Reviewed 17 Vue views, service/store boundaries, Go routes/handlers/models, SQL schema and deployment files.
- Confirmed sales-first priority and server deployment intent with the owner.
- Ran frontend checks, Go compilation/vet, clean migration, isolated router/database probes and desktop/mobile browser inspection.
- Produced findings, evidence and this ordered work plan. Existing application code and schema were left unchanged.
- Temporary review infrastructure and private keys removed; existing projects' services/data were not changed.
- **Next:** T01 baseline and reproducible environment, then T02 checked build repair. No implementation task is marked started or complete.

### 2026-09-16 — foundation implementation

- Saved the reviewed tree in Git before application edits; added recoverable, testable local setup.
- Implemented the foundation fixes and partial task progress listed above. Original review evidence remains unchanged as historical evidence. Baseline commit: `e9672e3`.
- Added [LOCAL_DEVELOPMENT.md](docs/LOCAL_DEVELOPMENT.md) and repeatable regression checks.
- Removed the temporary QA administrator, customer and refresh token after browser checks; stopped the local API, frontend and development PostgreSQL. The isolated development volume retains migrations but no QA records. Ignored development keys are preserved for subsequent sessions.
- **Next:** complete typed mutation/DTO boundaries, then customers and opportunities. M1 is not marked complete and production deployment remains blocked by functional and operational work.

### 2026-09-16 — frontend/backend integration

- Connected main module views to persistent APIs and added missing workflow routes, DTO mapping and migrations; see current batch above.
- Added `docs/API_COVERAGE.md`, `docs/API_ENDPOINTS.md`, module integration tests and frontend API-contract tests.
- Created and verified the requested local administrator; kept development services running for the owner.
- **Next:** customer/site/contact and user-management UI, role acceptance and remaining business/release gates. Historical foundation statements above describe the earlier state and are superseded by this batch.

### Template for future entries

`Date | Task IDs | Changes/files | Checks and results | Remaining risks/decisions | Next task`
