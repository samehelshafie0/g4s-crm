package integration

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Revising accepted quotes, fixed project price lists, kits, alerts and vendor codes.
func testRequestedChanges(t *testing.T, db *gorm.DB, r *gin.Engine, admin, customerID string) {
	call := func(t *testing.T, token, method, path string, body any, want int) map[string]any {
		t.Helper()
		raw, err := json.Marshal(body)
		must(t, err)
		req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		out := map[string]any{}
		if w.Body.Len() > 0 {
			must(t, json.Unmarshal(w.Body.Bytes(), &out))
		}
		if data, ok := out["data"].(map[string]any); ok {
			return data
		}
		return out
	}
	m := func(pairs ...any) map[string]any {
		out := map[string]any{}
		for i := 0; i < len(pairs); i += 2 {
			out[pairs[i].(string)] = pairs[i+1]
		}
		return out
	}
	message := func(res map[string]any) string {
		raw, _ := json.Marshal(res)
		return string(raw)
	}
	id := func(record map[string]any) string { return record["id"].(string) }
	list := func(res map[string]any) []any { return res["data"].([]any) }
	vendor := call(t, admin, "POST", "/manufacturers", m("name", "Changes Vendor", "code", "CHG-1", "vendorType", "both"), 201)
	product := func(t *testing.T, sku string, price float64) string {
		t.Helper()
		return id(call(t, admin, "POST", "/products", m("sku", sku, "name", sku+" item", "manufacturerId", vendor["id"], "unitCostOrigin", 50, "sellingPrice", price), 201))
	}
	job := func(t *testing.T, title string) string {
		t.Helper()
		return id(call(t, admin, "POST", "/opportunities", m("title", title, "customerId", customerID), 201))
	}
	item := func(rowID, productID string, qty, price float64) map[string]any {
		return m("id", rowID, "rowType", "item", "source", "product", "productId", productID, "description", "Line "+rowID, "quantity", qty, "multiplier", 1, "unitCost", 50, "unitPrice", price, "isSelected", true, "isPrintable", true)
	}
	save := func(t *testing.T, quoteID string, rows []any, extra map[string]any, want int) map[string]any {
		t.Helper()
		current := call(t, admin, "GET", "/quotes/"+quoteID, nil, 200)
		body := m("customerId", customerID, "lockVersion", current["lockVersion"], "currency", current["currency"], "vatPercent", 0, "rows", rows)
		for key, value := range extra {
			body[key] = value
		}
		return call(t, admin, "PUT", "/quotes/"+quoteID+"/builder", body, want)
	}
	lines := func(quote map[string]any) []map[string]any {
		out := []map[string]any{}
		for _, raw := range quote["lineItems"].([]any) {
			out = append(out, raw.(map[string]any))
		}
		return out
	}
	step := func(t *testing.T, quoteID string, actions ...string) {
		t.Helper()
		for _, action := range actions {
			call(t, admin, "PATCH", "/quotes/"+quoteID+"/"+action, m(), 200)
		}
	}
	revenue := func(t *testing.T) (float64, float64) {
		t.Helper()
		kpis := call(t, admin, "GET", "/dashboard/kpis", nil, 200)
		return kpis["totalRevenue"].(map[string]any)["value"].(float64), kpis["openQuotes"].(map[string]any)["value"].(float64)
	}

	t.Run("an accepted quote can be revised and its stock and orders follow", func(t *testing.T) {
		camera, cable, reader := product(t, "CHG-CAM", 100), product(t, "CHG-CABLE", 10), product(t, "CHG-READER", 40)
		oppID := job(t, "Revised after acceptance")
		first := id(call(t, admin, "POST", "/quotes", m("customerId", customerID, "opportunityId", oppID, "vatPercent", 0), 201))
		saved := save(t, first, []any{item("a", camera, 5, 100), item("b", cable, 10, 10), item("c", reader, 1, 40)}, nil, 200)
		oldLines := lines(saved)
		step(t, first, "submit", "approve", "send", "accept")
		before, openBefore := revenue(t)

		// Goods committed to the accepted version: 2 cameras held, 3 on order, 4 cables on order.
		call(t, admin, "POST", "/inventory/movements/adjustment", m("productId", camera, "warehouseLocation", "riyadh-main", "qty", 2, "reason", "Opening stock"), 200)
		hold := call(t, admin, "POST", "/inventory/reservations", m("productId", camera, "warehouseLocation", "riyadh-main", "qty", 2, "source", "quote", "quoteLineItemId", oldLines[0]["id"]), 201)
		po := call(t, admin, "POST", "/procurement/purchase-orders", m("supplierName", "Changes Vendor", "currency", "SAR", "sourceQuoteId", first, "items", []any{
			m("productId", camera, "quantity", 3, "unitCost", 50, "quoteLineItemId", oldLines[0]["id"]), m("productId", cable, "quantity", 4, "unitCost", 5, "quoteLineItemId", oldLines[1]["id"])}), 201)

		revision := call(t, admin, "POST", "/quotes/"+first+"/revisions", m("reason", "Customer added cameras"), 201)
		second := id(revision)
		if revision["status"] != "draft" || revision["version"] != float64(2) || revision["acceptedAt"] != nil {
			t.Fatal("revision should be a clean draft", revision)
		}
		draft := call(t, admin, "GET", "/quotes/"+second, nil, 200)
		if draft["acceptedVersion"] != float64(1) || draft["projectId"] != oppID {
			t.Fatal("the draft should name the version still in force", draft)
		}
		// While the draft is open the first version is still the sale everywhere.
		if now, open := revenue(t); now != before || open != openBefore {
			t.Fatalf("revising changed revenue %v→%v or open quotes %v→%v", before, now, openBefore, open)
		}
		opp := call(t, admin, "GET", "/opportunities/"+oppID, nil, 200)
		if opp["acceptedQuote"].(map[string]any)["version"] != float64(1) || opp["currentQuote"].(map[string]any)["version"] != float64(2) {
			t.Fatal(opp)
		}
		if demand := call(t, admin, "GET", "/procurement/job-demands/"+first, nil, 200); demand["version"] != float64(1) {
			t.Fatal("the job left purchasing while its revision was a draft", demand)
		}
		// The accepted version itself stays frozen.
		save(t, first, []any{item("a", camera, 9, 1)}, nil, 422)

		newLines := lines(draft)
		row := func(line map[string]any, productID string, qty, price float64) map[string]any {
			return item(id(line), productID, qty, price)
		}
		// Four cameras cannot cover the five already held or ordered.
		save(t, second, []any{row(newLines[0], camera, 4, 100), row(newLines[1], cable, 10, 10)}, nil, 200)
		res := call(t, admin, "PATCH", "/quotes/"+second+"/submit", m(), 400)
		if !strings.Contains(message(res), "5 units held or on order") {
			t.Fatal("the refusal should say what is committed", res)
		}
		// Cable line deleted and entered again; the reader, never bought, dropped.
		final := lines(save(t, second, []any{row(newLines[0], camera, 8, 100), item("again", cable, 6, 10)}, nil, 200))
		step(t, second, "submit", "approve", "send", "accept")

		if now, _ := revenue(t); now != before-640+860 {
			t.Fatalf("revenue %v should swap the first version for the second (was %v)", now, before)
		}
		moved := call(t, admin, "GET", "/procurement/purchase-orders/"+id(po), nil, 200)
		if moved["sourceQuoteId"] != second {
			t.Fatal("the order still points at the replaced version", moved["sourceQuoteId"])
		}
		var held string
		must(t, db.Raw("SELECT quote_line_item_id FROM stock_reservations WHERE id = ?", hold["id"]).Scan(&held).Error)
		if held != final[0]["id"] {
			t.Fatal("the stock hold did not follow its line")
		}
		demand := call(t, admin, "GET", "/procurement/job-demands/"+second, nil, 200)
		remaining := map[string]float64{}
		for _, raw := range demand["lineItems"].([]any) {
			line := raw.(map[string]any)
			remaining[line["productId"].(string)] = line["remainingQty"].(float64)
		}
		if remaining[camera] != 3 || remaining[cable] != 2 {
			t.Fatal("goods already bought would be bought again", remaining)
		}
		call(t, admin, "GET", "/procurement/job-demands/"+first, nil, 404)
		// The replaced version takes no new goods, and the moved order still proceeds.
		call(t, admin, "POST", "/inventory/reservations", m("productId", cable, "warehouseLocation", "riyadh-main", "qty", 1, "source", "quote", "quoteLineItemId", oldLines[1]["id"]), 400)
		call(t, admin, "PATCH", "/procurement/purchase-orders/"+id(po)+"/status", m("status", "pending-approval"), 200)
		// Price history shows the sale once.
		if history := list(call(t, admin, "GET", "/products/"+camera+"/sales-history?customerId="+customerID, nil, 200)); len(history) != 1 {
			t.Fatal("the replaced version is still in price history", history)
		}
	})

	t.Run("a revised sale keeps one contract and a dropped revision restores it", func(t *testing.T) {
		sensor := product(t, "CHG-SENSOR", 100)
		first := id(call(t, admin, "POST", "/quotes", m("customerId", customerID, "opportunityId", job(t, "Contracted then revised"), "vatPercent", 0), 201))
		save(t, first, []any{item("a", sensor, 1, 100)}, nil, 200)
		step(t, first, "submit", "approve", "send", "accept")
		terms := m("title", "Job contract", "type", "project", "startDate", "2026-12-01", "endDate", "2027-12-01")
		contract := call(t, admin, "POST", "/quotes/"+first+"/convert-to-contract", terms, 201)
		dropped := id(call(t, admin, "POST", "/quotes/"+first+"/revisions", m("reason", "Thought about it"), 201))
		call(t, admin, "DELETE", "/quotes/"+dropped, nil, 200)
		if restored := call(t, admin, "GET", "/quotes/"+first, nil, 200); restored["isCurrent"] != true || restored["status"] != "accepted" || restored["acceptedAt"] == nil {
			t.Fatal(restored)
		}
		second := id(call(t, admin, "POST", "/quotes/"+first+"/revisions", m("reason", "Two sensors"), 201))
		step(t, second, "submit", "approve", "send", "accept")
		if again := call(t, admin, "POST", "/quotes/"+second+"/convert-to-contract", terms, 200); again["id"] != contract["id"] {
			t.Fatal("a second contract was opened for the same sale", again)
		}
	})

	t.Run("a project price list is fixed for that project and locks its prices", func(t *testing.T) {
		camera, extra := product(t, "FIX-CAM", 100), product(t, "FIX-EXTRA", 70)
		projectID, otherID := job(t, "Fixed price project"), job(t, "Unrelated project")
		book := call(t, admin, "POST", "/price-books", m("name", "Project fixed list", "type", "contract", "opportunityId", projectID), 201)
		if book["customerId"] != customerID || book["opportunityTitle"] != "Fixed price project" || book["opportunityNumber"] == "" {
			t.Fatal("the list should take its customer from the project", book)
		}
		call(t, admin, "PUT", "/price-books/"+id(book)+"/entries", m("entries", []any{m("kind", "product", "productId", camera, "customPrice", 82.5)}), 200)

		res := call(t, admin, "POST", "/quotes", m("customerId", customerID, "opportunityId", otherID, "priceBookId", book["id"]), 400)
		if !strings.Contains(message(res), "fixed for OPP-") {
			t.Fatal("the refusal should name the project", res)
		}
		quoteID := id(call(t, admin, "POST", "/quotes", m("customerId", customerID, "opportunityId", projectID, "vatPercent", 0), 201))
		// Priced before the list was chosen, and not on it: left alone.
		outside := lines(save(t, quoteID, []any{item("x", extra, 1, 70)}, nil, 200))[0]
		tampered := item("new", camera, 2, 999)
		tampered["discountPercent"] = 50
		saved := save(t, quoteID, []any{item(id(outside), extra, 1, 65), tampered}, m("priceBookId", book["id"]), 200)
		got := lines(saved)
		if got[1]["unitPrice"] != 82.5 || got[1]["discountPercent"] != float64(0) || got[0]["unitPrice"] != float64(65) || saved["total"] != float64(230) {
			t.Fatal("fixed prices were not applied", saved)
		}
		must(t, db.Exec("INSERT INTO exchange_rates (from_currency, to_currency, current_rate, effective_date) VALUES ('USD', 'SAR', 3.75, now()) ON CONFLICT (from_currency, to_currency) DO UPDATE SET current_rate = 3.75").Error)
		usd := call(t, admin, "POST", "/quotes/"+quoteID+"/currency", m("currency", "USD"), 200)
		if lines(usd)[1]["unitPrice"] != float64(22) {
			t.Fatal("the fixed price was not converted from the list", lines(usd)[1])
		}
		call(t, admin, "POST", "/quotes/"+quoteID+"/currency", m("currency", "SAR"), 200)

		// An expired list still saves what it priced, but adds nothing new.
		call(t, admin, "PATCH", "/price-books/"+id(book), m("validTo", "2020-01-01"), 200)
		current := lines(call(t, admin, "GET", "/quotes/"+quoteID, nil, 200))
		keep := []any{item(id(current[0]), extra, 1, 65), item(id(current[1]), camera, 3, 1)}
		saved = save(t, quoteID, keep, m("priceBookId", book["id"]), 200)
		if lines(saved)[1]["unitPrice"] != 82.5 {
			t.Fatal(saved)
		}
		res = save(t, quoteID, append(keep, item("late", camera, 1, 82.5)), m("priceBookId", book["id"]), 400)
		if !strings.Contains(message(res), "expired on 2020-01-01") {
			t.Fatal(res)
		}
		call(t, admin, "PATCH", "/price-books/"+id(book), m("validTo", nil), 200)
		// The list cannot be moved away from a draft that is priced from it.
		call(t, admin, "PATCH", "/price-books/"+id(book), m("opportunityId", otherID), 400)

		// Later orders of the same project, raised inside its contract, use the list too.
		step(t, quoteID, "submit", "approve", "send", "accept")
		contract := call(t, admin, "POST", "/quotes/"+quoteID+"/convert-to-contract", m("title", "Fixed project", "type", "project", "startDate", "2026-12-01", "endDate", "2027-12-01"), 201)
		call(t, admin, "PATCH", "/contracts/"+id(contract)+"/activate", m(), 200)
		renewal := call(t, admin, "POST", "/contracts/"+id(contract)+"/renew", m(), 201)
		order := call(t, admin, "POST", "/quotes", m("customerId", customerID, "contractId", renewal["id"], "priceBookId", book["id"], "vatPercent", 0, "lineItems", []any{
			m("category", "materials", "productId", camera, "description", "Camera", "quantity", 1, "unitCost", 50, "unitPrice", 500)}), 201)
		if order["total"] != 82.5 {
			t.Fatal("a contract order of the project should take the fixed price", order)
		}
	})

	t.Run("kits hold items of their list and cannot outlive them", func(t *testing.T) {
		camera, mount := product(t, "KIT-CAM", 100), product(t, "KIT-MOUNT", 20)
		service := call(t, admin, "POST", "/services", m("sku", "KIT-SVC", "name", "Kit install", "unitCost", 10, "unitPrice", 30), 201)
		path := "/price-books/" + id(call(t, admin, "POST", "/price-books", m("name", "Kit list", "type", "standard"), 201))
		entries := []any{m("kind", "product", "productId", camera, "customPrice", 90), m("kind", "service", "serviceId", service["id"], "customPrice", 25)}
		part := func(kind string, itemID any, qty float64) map[string]any {
			return m("kind", kind, "itemId", itemID, "quantity", qty)
		}
		kit := m("name", "Entrance  kit", "items", []any{part("product", camera, 2), part("service", service["id"], 1.5)})
		// Rejected whole: a kit item outside the list, the same name twice, an empty kit.
		call(t, admin, "PUT", path+"/entries", m("entries", entries, "kits", []any{m("name", "Bad", "items", []any{part("product", mount, 1)})}), 400)
		call(t, admin, "PUT", path+"/entries", m("entries", entries, "kits", []any{kit, m("name", "entrance kit", "items", []any{part("product", camera, 1)})}), 400)
		call(t, admin, "PUT", path+"/entries", m("entries", entries, "kits", []any{m("name", "Empty", "items", []any{})}), 400)
		if book := call(t, admin, "GET", path, nil, 200); len(book["entries"].([]any)) != 0 || len(book["kits"].([]any)) != 0 {
			t.Fatal("a rejected save left something behind", book)
		}
		saved := call(t, admin, "PUT", path+"/entries", m("entries", entries, "kits", []any{kit}), 200)
		stored := saved["kits"].([]any)[0].(map[string]any)
		parts := stored["items"].([]any)
		if stored["name"] != "Entrance kit" || len(parts) != 2 || parts[0].(map[string]any)["itemId"] != camera || parts[1].(map[string]any)["quantity"] != 1.5 {
			t.Fatal(stored)
		}
		// A save that does not mention kits keeps them, and an item in use stays.
		if kept := call(t, admin, "PUT", path+"/entries", m("entries", entries), 200); len(kept["kits"].([]any)) != 1 {
			t.Fatal(kept)
		}
		res := call(t, admin, "PUT", path+"/entries", m("entries", entries[1:]), 400)
		if !strings.Contains(message(res), "Entrance kit") {
			t.Fatal("the refusal should name the kit", res)
		}
		for _, raw := range list(call(t, admin, "GET", path+"/entries", nil, 200)) {
			call(t, admin, "DELETE", path+"/entries/"+id(raw.(map[string]any)), nil, 400)
		}
		call(t, admin, "PUT", path+"/entries", m("entries", entries, "kits", []any{}), 200)
	})

	t.Run("alerts list only work the user can act on and clear when it is done", func(t *testing.T) {
		counts := func(token string) map[string]float64 {
			out := map[string]float64{}
			for _, raw := range list(call(t, token, "GET", "/notifications", nil, 200)) {
				alert := raw.(map[string]any)
				out[alert["type"].(string)] = alert["count"].(float64)
			}
			return out
		}
		login := func(email, role, department string) string {
			call(t, admin, "POST", "/users", m("firstName", "Alert", "lastName", "User", "email", email, "password", "AlertTest123!", "role", role, "department", department), 201)
			return call(t, "", "POST", "/auth/login", m("email", email, "password", "AlertTest123!"), 200)["accessToken"].(string)
		}
		manager, warehouse := login("alert-manager@example.test", "sales_manager", "sales"), login("alert-store@example.test", "warehouse_manager", "operations")
		start := counts(admin)
		leader := call(t, admin, "GET", "/auth/me", nil, 200)
		team := call(t, admin, "POST", "/teams", m("name", "Alert team", "department", "sales", "leaderId", leader["id"]), 201)
		lamp := product(t, "ALERT-LAMP", 10)
		quoteID := id(call(t, admin, "POST", "/quotes", m("customerId", customerID, "opportunityId", job(t, "Alert job"), "teamId", team["id"], "vatPercent", 0), 201))
		save(t, quoteID, []any{item("a", lamp, 1, 10)}, nil, 200)
		managerBefore := counts(manager)
		step(t, quoteID, "submit")
		if got := counts(admin); got["quotes-to-approve"] != start["quotes-to-approve"]+1 {
			t.Fatal("approver not alerted", got)
		}
		// Another team's quote: this manager could not approve it, so is not asked to.
		if got := counts(manager); got["quotes-to-approve"] != managerBefore["quotes-to-approve"] {
			t.Fatal("alerted about a quote only its team leader can approve", got)
		}
		step(t, quoteID, "approve")
		if got := counts(admin); got["quotes-to-approve"] != start["quotes-to-approve"] || got["quotes-to-send"] != start["quotes-to-send"]+1 {
			t.Fatal("the alert should move on with the work", got)
		}
		stock := counts(warehouse)
		for kind := range stock {
			if strings.HasPrefix(kind, "quotes") || strings.HasPrefix(kind, "orders") || strings.HasPrefix(kind, "contracts") {
				t.Fatal("storekeeper alerted about work outside the store", stock)
			}
		}
		call(t, "", "GET", "/notifications", nil, 401)
	})

	t.Run("vendor codes are unique whatever their case and say who holds them", func(t *testing.T) {
		res := call(t, admin, "POST", "/manufacturers", m("name", "Other Vendor", "code", " chg-1 ", "vendorType", "supplier"), 409)
		if !strings.Contains(message(res), "already used by Changes Vendor") {
			t.Fatal(res)
		}
		gone := call(t, admin, "POST", "/manufacturers", m("name", "Gone Vendor", "code", "GONE", "vendorType", "supplier"), 201)
		call(t, admin, "DELETE", "/manufacturers/"+id(gone), nil, 204)
		if res := call(t, admin, "POST", "/manufacturers", m("name", "New Vendor", "code", "gone", "vendorType", "supplier"), 409); !strings.Contains(message(res), "Gone Vendor") {
			t.Fatal(res)
		}
		call(t, admin, "PATCH", "/manufacturers/"+id(vendor), m("country", "Saudi Arabia"), 200)
	})
}
