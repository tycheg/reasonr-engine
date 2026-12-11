package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestMCP checks the model's MCP server (RFC §31.3.2): a taxi customer sees
// their tools (not the driver's or the admin's), orders a taxi and reads
// the order card; a repeated call in the same session does not run the
// command twice.
func TestMCP(t *testing.T) {
	e, _ := newEnv(t)
	cust := as("Customer", c1)
	rpc := func(who, session, id, method, params string) map[string]any {
		t.Helper()
		body := `{"jsonrpc":"2.0","id":` + id + `,"method":"` + method + `","params":` + params + `}`
		r := e.do("POST", "/mcp", who, body, "Mcp-Session-Id", session)
		if r.status != 200 || r.body["error"] != nil {
			t.Fatalf("%s: %d %s", method, r.status, r.raw)
		}
		return r.body["result"].(map[string]any)
	}
	init := e.do("POST", "/mcp", cust, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	session := init.header.Get("Mcp-Session-Id")
	if init.status != 200 || session == "" || !strings.Contains(init.raw, `"tools"`) {
		t.Fatalf("initialize: %d %v %s", init.status, init.header, init.raw)
	}
	list := rpc(cust, session, "2", "tools/list", `{}`)
	b, _ := json.Marshal(list)
	names := string(b)
	for _, want := range []string{`"Ordering.Customer.OrderTaxi"`, `"Ordering.Order.Card"`, `"readOnlyHint":true`} {
		if !strings.Contains(names, want) {
			t.Fatalf("the customer's tools/list has no %s", want)
		}
	}
	for _, not := range []string{`"Dispatch.Driver.Register"`, `"Ordering.Order.List"`, `"Ordering.Customer.Forget"`} {
		if strings.Contains(names, not) {
			t.Fatalf("the customer's tools/list has someone else's or a hidden %s", not)
		}
	}
	// The description is @mcp.
	described := false
	for _, tool := range list["tools"].([]any) {
		if tool := tool.(map[string]any); tool["name"] == "Ordering.Customer.Profile" {
			described = tool["description"] == "The signed-in customer's phone and whether they are blocked."
		}
	}
	if !described {
		t.Fatal("Profile has no @mcp description")
	}
	// @mcp(hidden) is no tool, even called by name.
	hidden := e.do("POST", "/mcp", cust, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"Ordering.Customer.Forget","arguments":{"id":"`+c1+`"}}}`, "Mcp-Session-Id", session)
	if !strings.Contains(hidden.raw, "no tool Ordering.Customer.Forget") {
		t.Fatalf("a hidden tool called: %s", hidden.raw)
	}
	call := func(id, name, args string) map[string]any {
		return rpc(cust, session, id, "tools/call", `{"name":"`+name+`","arguments":`+args+`}`)
	}
	if r := call("3", "Ordering.Customer.SignUp", `{"id":"`+c1+`","phoneNumber":"+79990000000"}`); r["isError"] != false {
		t.Fatalf("SignUp: %v", r)
	}
	order := `{"id":"` + c1 + `","orderId":"` + o1 + `","orderRoute":{"from":{"lat":55.75,"lon":37.62},"to":{"lat":55.8,"lon":37.6},"distanceKm":3},"requestedClass":"economy"}`
	first := call("4", "Ordering.Customer.OrderTaxi", order)
	again := call("4", "Ordering.Customer.OrderTaxi", order) // the agent repeats the call
	if first["isError"] != false || again["isError"] != false {
		t.Fatalf("OrderTaxi: %v / %v", first, again)
	}
	card := call("5", "Ordering.Order.Card", `{"orderId":"`+o1+`"}`)
	res, _ := card["structuredContent"].(map[string]any)["result"].(map[string]any)
	if card["isError"] != false || res["status"] != "searching" {
		t.Fatalf("Card: %v", card)
	}
	// A second command in another session is a model error: the customer already has an order.
	if r := rpc(cust, "other", "4", "tools/call", `{"name":"Ordering.Customer.OrderTaxi","arguments":`+order+`}`); r["isError"] != true {
		t.Fatalf("a second order: %v", r)
	}
	// A query's list is its result, as an object is.
	found := rpc(admin, "", "6", "tools/call", `{"name":"Ordering.Customer.FindByPhone","arguments":{"phoneNumber":"+79990000000"}}`)
	if rows, _ := found["structuredContent"].(map[string]any)["result"].([]any); found["isError"] != false || len(rows) != 1 {
		t.Fatalf("FindByPhone: %v", found)
	}
}

// TestProtectedResource: the MCP resource metadata names the authorization
// servers; an issuer per tenant ({tenant}, a realm per tenant) is that of
// the tenant the request names, the default one else. An agent without a
// token is refused from initialize on, with the metadata's address, so it
// signs in before it starts.
func TestProtectedResource(t *testing.T) {
	e, _ := newEnv(t)
	for path, want := range map[string]string{
		"/.well-known/oauth-protected-resource":             `["https://sso.example.com/realms/default","https://idp.example.com"]`,
		"/.well-known/oauth-protected-resource?tenant=acme": `["https://sso.example.com/realms/acme","https://idp.example.com"]`,
	} {
		r := e.do("GET", path, "", "")
		b, _ := json.Marshal(r.body["authorization_servers"])
		if r.status != 200 || string(b) != want {
			t.Errorf("%s: %d %s", path, r.status, b)
		}
	}
	for path, want := range map[string]string{
		"/mcp":             `/.well-known/oauth-protected-resource"`,
		"/mcp?tenant=acme": `/.well-known/oauth-protected-resource?tenant=acme"`,
	} {
		r := e.do("POST", path, "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
		if h := r.header.Get("WWW-Authenticate"); r.status != 401 || !strings.HasPrefix(h, `Bearer resource_metadata="http://`) || !strings.HasSuffix(h, want) {
			t.Errorf("%s without a token: %d %q", path, r.status, h)
		}
	}
	if r := e.do("POST", "/mcp", as("Customer", c1), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`); r.status != 200 || r.header.Get("WWW-Authenticate") != "" {
		t.Errorf("initialize with a token: %d %v", r.status, r.header)
	}
}
