# Backend endpoint inventory

Updated 2026-12-26 from `crm-api/internal/router/router.go`. 189 registered routes. This is a route inventory, not a claim that every role or edge case is tested. See [API coverage](API_COVERAGE.md) for behavior and remaining gaps. Password email recovery routes return 501 until configured.

| Method | Path | Permission |
|---|---|---|
| PATCH | `/api/v1/auth/change-password` | `Authenticated` |
| POST | `/api/v1/auth/forgot-password` | `Public` |
| POST | `/api/v1/auth/login` | `Public` (rate-limited on failures: 429 + Retry-After) |
| POST | `/api/v1/auth/logout` | `Authenticated` |
| GET | `/api/v1/auth/me` | `Authenticated` |
| PATCH | `/api/v1/auth/me` | `Authenticated` |
| POST | `/api/v1/auth/refresh` | `Public` |
| POST | `/api/v1/auth/register` | `users:create` |
| POST | `/api/v1/auth/reset-password` | `Public` |
| GET | `/api/v1/catalog` | `products:read` |
| GET | `/api/v1/contracts` | `contracts:read` |
| POST | `/api/v1/contracts` | `contracts:create` |
| DELETE | `/api/v1/contracts/:id` | `contracts:delete` |
| GET | `/api/v1/contracts/:id` | `contracts:read` |
| PATCH | `/api/v1/contracts/:id` | `contracts:update` |
| GET | `/api/v1/contracts/:id/quotes` | `contracts:read` |
| PATCH | `/api/v1/contracts/:id/activate` | `contracts:approve` |
| POST | `/api/v1/contracts/:id/renew` | `contracts:create` |
| PATCH | `/api/v1/contracts/:id/terminate` | `contracts:approve` |
| GET | `/api/v1/contracts/expiring` | `contracts:read` |
| GET | `/api/v1/customers` | `customers:read` |
| POST | `/api/v1/customers` | `customers:create` |
| DELETE | `/api/v1/customers/:id` | `customers:delete` |
| GET | `/api/v1/customers/:id` | `customers:read` |
| PATCH | `/api/v1/customers/:id` | `customers:update` |
| GET | `/api/v1/customers/:id/contacts` | `customers:read` |
| POST | `/api/v1/customers/:id/contacts` | `customers:update` |
| DELETE | `/api/v1/customers/:id/contacts/:contactId` | `customers:update` |
| PATCH | `/api/v1/customers/:id/contacts/:contactId` | `customers:update` |
| GET | `/api/v1/customers/:id/sites` | `customers:read` |
| POST | `/api/v1/customers/:id/sites` | `customers:update` |
| DELETE | `/api/v1/customers/:id/sites/:siteId` | `customers:update` |
| PATCH | `/api/v1/customers/:id/sites/:siteId` | `customers:update` |
| GET | `/api/v1/customers/lookup` | `customers:read` |
| GET | `/api/v1/delivery` | `projects:read` |
| GET | `/api/v1/notifications` | `Authenticated` (each alert needs the permission to act on it) |
| GET | `/api/v1/dashboard/alerts` | `dashboard:read` AND `quotes:read` |
| GET | `/api/v1/dashboard/expiring-quotes` | `dashboard:read` AND `quotes:read` |
| GET | `/api/v1/dashboard/kpis` | `dashboard:read` AND `quotes:read` |
| GET | `/api/v1/dashboard/pipeline` | `dashboard:read` AND `quotes:read` |
| GET | `/api/v1/dashboard/recent-activity` | `dashboard:read` AND `quotes:read` |
| GET | `/api/v1/dashboard/recent-quotes` | `dashboard:read` AND `quotes:read` |
| GET | `/api/v1/dashboard/sales-performance` | `dashboard:read` AND `quotes:read` |
| GET | `/api/v1/dashboard/top-customers` | `dashboard:read` AND `quotes:read` |
| GET | `/api/v1/documents` | `documents:read` |
| POST | `/api/v1/documents` | `documents:create` |
| DELETE | `/api/v1/documents/:id` | `documents:delete` |
| GET | `/api/v1/documents/:id` | `documents:read` |
| PATCH | `/api/v1/documents/:id` | `documents:update` |
| GET | `/api/v1/documents/:id/download` | `documents:read` |
| POST | `/api/v1/documents/:id/links` | `documents:update` |
| DELETE | `/api/v1/documents/:id/links/:linkId` | `documents:update` |
| GET | `/api/v1/documents/:id/versions` | `documents:read` |
| POST | `/api/v1/documents/:id/versions` | `documents:update` |
| GET | `/api/v1/documents/:id/versions/:versionId/download` | `documents:read` |
| GET | `/api/v1/exchange-rates` | `exchange-rates:read` |
| POST | `/api/v1/exchange-rates` | `exchange-rates:update` |
| GET | `/api/v1/exchange-rates/:id` | `exchange-rates:read` |
| PATCH | `/api/v1/exchange-rates/:id` | `exchange-rates:update` |
| POST | `/api/v1/exchange-rates/refresh` | `exchange-rates:update` |
| GET | `/api/v1/inventory/movements` | `inventory:read` |
| POST | `/api/v1/inventory/movements/adjustment` | `inventory:update` |
| POST | `/api/v1/inventory/movements/transfer` | `inventory:create` |
| GET | `/api/v1/inventory/reservations` | `inventory:read` |
| POST | `/api/v1/inventory/reservations` | `inventory:create` |
| PATCH | `/api/v1/inventory/reservations/:id/fulfill` | `inventory:update` |
| PATCH | `/api/v1/inventory/reservations/:id/release` | `inventory:update` |
| GET | `/api/v1/inventory/stock` | `inventory:read` |
| PATCH | `/api/v1/inventory/stock/:id/reorder-level` | `inventory:update` |
| GET | `/api/v1/inventory/stock/by-product/:productId` | `inventory:read` |
| GET | `/api/v1/inventory/stock/by-warehouse/:location` | `inventory:read` |
| GET | `/api/v1/inventory/stock/low-stock` | `inventory:read` |
| GET | `/api/v1/manufacturers` | `manufacturers:read` |
| POST | `/api/v1/manufacturers` | `manufacturers:create` |
| DELETE | `/api/v1/manufacturers/:id` | `manufacturers:delete` |
| GET | `/api/v1/manufacturers/:id` | `manufacturers:read` |
| PATCH | `/api/v1/manufacturers/:id` | `manufacturers:update` |
| GET | `/api/v1/manufacturers/:id/categories` | `manufacturers:read` |
| POST | `/api/v1/manufacturers/:id/categories` | `manufacturers:update` |
| DELETE | `/api/v1/manufacturers/:id/categories/:categoryId` | `manufacturers:update` |
| PATCH | `/api/v1/manufacturers/:id/categories/:categoryId` | `manufacturers:update` |
| GET | `/api/v1/opportunities` | `opportunities:read` |
| POST | `/api/v1/opportunities` | `opportunities:create` |
| DELETE | `/api/v1/opportunities/:id` | `opportunities:delete` |
| GET | `/api/v1/opportunities/:id` | `opportunities:read` |
| PATCH | `/api/v1/opportunities/:id` | `opportunities:update` |
| GET | `/api/v1/opportunities/:id/activity` | `opportunities:read` |
| PATCH | `/api/v1/opportunities/:id/delivery` | `projects:update` |
| GET | `/api/v1/opportunities/:id/fulfilment` | `opportunities:read` or `projects:read` |
| PATCH | `/api/v1/opportunities/:id/stage` | `opportunities:update` |
| GET | `/api/v1/opportunities/pipeline` | `opportunities:read` |
| GET | `/api/v1/price-books` | `price-books:read` |
| POST | `/api/v1/price-books` | `price-books:create` |
| DELETE | `/api/v1/price-books/:id` | `price-books:delete` |
| GET | `/api/v1/price-books/:id` | `price-books:read` |
| PATCH | `/api/v1/price-books/:id` | `price-books:update` |
| GET | `/api/v1/price-books/:id/entries` | `price-books:read` |
| POST | `/api/v1/price-books/:id/entries` | `price-books:update` |
| PUT | `/api/v1/price-books/:id/entries` | `price-books:update` (also saves the book's `kits`) |
| DELETE | `/api/v1/price-books/:id/entries/:entryId` | `price-books:update` |
| PATCH | `/api/v1/price-books/:id/entries/:entryId` | `price-books:update` |
| GET | `/api/v1/procurement/goods-receipts` | `procurement:read` |
| POST | `/api/v1/procurement/goods-receipts` | `procurement:create` OR `inventory:update` |
| GET | `/api/v1/procurement/goods-receipts/:id` | `procurement:read` |
| PATCH | `/api/v1/procurement/goods-receipts/:id/items/:itemId/return` | `procurement:update` OR `inventory:update` |
| GET | `/api/v1/procurement/purchase-orders` | `procurement:read` |
| POST | `/api/v1/procurement/purchase-orders` | `procurement:create` |
| DELETE | `/api/v1/procurement/purchase-orders/:id` | `procurement:delete` |
| GET | `/api/v1/procurement/purchase-orders/:id` | `procurement:read` |
| PATCH | `/api/v1/procurement/purchase-orders/:id` | `procurement:update` |
| PATCH | `/api/v1/procurement/purchase-orders/:id/approve` | `procurement:approve` |
| PATCH | `/api/v1/procurement/purchase-orders/:id/status` | `procurement:update` |
| GET | `/api/v1/procurement/job-demands` | `procurement:read` OR `inventory:read` |
| GET | `/api/v1/procurement/job-demands/:id` | `procurement:read` OR `inventory:read` |
| GET | `/api/v1/procurement/supplier-items` | `procurement:read` |
| POST | `/api/v1/procurement/supplier-items` | `procurement:create` |
| DELETE | `/api/v1/procurement/supplier-items/:id` | `procurement:delete` |
| PATCH | `/api/v1/procurement/supplier-items/:id` | `procurement:update` |
| GET | `/api/v1/procurement/supplier-quotes` | `procurement:read` |
| POST | `/api/v1/procurement/supplier-quotes` | `procurement:create` |
| DELETE | `/api/v1/procurement/supplier-quotes/:id` | `procurement:delete` |
| GET | `/api/v1/procurement/supplier-quotes/:id` | `procurement:read` |
| PATCH | `/api/v1/procurement/supplier-quotes/:id` | `procurement:update` |
| POST | `/api/v1/procurement/supplier-quotes/:id/convert-to-po` | `procurement:create` |
| PATCH | `/api/v1/procurement/supplier-quotes/:id/status` | `procurement:update` |
| GET | `/api/v1/products` | `products:read` |
| POST | `/api/v1/products` | `products:create` |
| DELETE | `/api/v1/products/:id` | `products:delete` |
| GET | `/api/v1/products/:id` | `products:read` |
| PATCH | `/api/v1/products/:id` | `products:update` |
| GET | `/api/v1/products/:id/documents` | `products:read` |
| POST | `/api/v1/products/:id/documents` | `products:update, documents:read` |
| DELETE | `/api/v1/products/:id/documents/:documentId` | `products:update` |
| GET | `/api/v1/products/:id/price-history` | `products:read` |
| POST | `/api/v1/products/:id/price-history` | `products:update` |
| GET | `/api/v1/products/:id/vendors` | `products:read` |
| POST | `/api/v1/products/:id/vendors` | `products:update` |
| DELETE | `/api/v1/products/:id/vendors/:vendorId` | `products:update` |
| PATCH | `/api/v1/products/:id/vendors/:vendorId` | `products:update` |
| POST | `/api/v1/products/recalculate-costs` | `products:update` |
| GET | `/api/v1/products/import-template` | `products:create` or `products:update` |
| POST | `/api/v1/products/import` | `products:create` + `products:update` |
| POST | `/api/v1/extract/pdf-tables` | `products:create` or `procurement:create` |
| GET | `/api/v1/quotes` | `quotes:read` |
| POST | `/api/v1/quotes` | `quotes:create` |
| DELETE | `/api/v1/quotes/:id` | `quotes:delete` |
| GET | `/api/v1/quotes/:id` | `quotes:read` |
| PATCH | `/api/v1/quotes/:id` | `quotes:update` |
| PATCH | `/api/v1/quotes/:id/accept` | `quotes:update` |
| GET | `/api/v1/quotes/:id/activity` | `quotes:read` |
| PATCH | `/api/v1/quotes/:id/approve` | `quotes:approve` |
| GET | `/api/v1/quotes/:id/builder` | `quotes:read` |
| GET | `/api/v1/quotes/:id/pdf` | `quotes:read` |
| PUT | `/api/v1/quotes/:id/builder` | `quotes:update` |
| POST | `/api/v1/quotes/:id/convert-to-contract` | `contracts:create` |
| POST | `/api/v1/quotes/:id/currency` | `quotes:update` |
| PATCH | `/api/v1/quotes/:id/decline` | `quotes:update` |
| POST | `/api/v1/quotes/:id/recalculate` | `quotes:update` |
| PATCH | `/api/v1/quotes/:id/reject` | `quotes:approve` |
| POST | `/api/v1/quotes/:id/revisions` | `quotes:create` |
| PATCH | `/api/v1/quotes/:id/send` | `quotes:update` |
| PATCH | `/api/v1/quotes/:id/submit` | `quotes:update` |
| GET | `/api/v1/quotes/:id/versions` | `quotes:read` |
| GET | `/api/v1/recurring-services` | `recurring-services:read` |
| POST | `/api/v1/recurring-services` | `recurring-services:create` |
| DELETE | `/api/v1/recurring-services/:id` | `recurring-services:delete` |
| GET | `/api/v1/recurring-services/:id` | `recurring-services:read` |
| PATCH | `/api/v1/recurring-services/:id` | `recurring-services:update` |
| GET | `/api/v1/services` | `products:read` |
| POST | `/api/v1/services` | `products:create` |
| DELETE | `/api/v1/services/:id` | `products:delete` |
| GET | `/api/v1/services/:id` | `products:read` |
| PATCH | `/api/v1/services/:id` | `products:update` |
| GET | `/api/v1/teams` | `teams:read` |
| POST | `/api/v1/teams` | `teams:create` |
| DELETE | `/api/v1/teams/:id` | `teams:delete` |
| GET | `/api/v1/teams/:id` | `teams:read` |
| PATCH | `/api/v1/teams/:id` | `teams:update` |
| POST | `/api/v1/teams/:id/members` | `teams:update` |
| DELETE | `/api/v1/teams/:id/members/:userId` | `teams:update` |
| GET | `/api/v1/users` | `users:read` |
| POST | `/api/v1/users` | `users:create` |
| DELETE | `/api/v1/users/:id` | `users:delete` |
| GET | `/api/v1/users/:id` | `users:read` |
| PATCH | `/api/v1/users/:id` | `users:update` |
| PATCH | `/api/v1/users/:id/password` | `users:update` |
| GET | `/api/v1/users/lookup` | `Authenticated` |
| GET | `/health` | `Public` |
| GET | `/ready` | `Public` |
