package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/store"
)

// The OpenAPI document is the v1 contract for the web UI, the Flutter app's generated client and
// third-party scripts. These tests keep it in lockstep with the registered routes and with the
// JSON the handlers actually return.

var httpMethods = []string{"get", "post", "put", "patch", "delete"}

type openAPIDoc struct {
	Paths      map[string]map[string]any `yaml:"paths"`
	Components struct {
		Schemas map[string]any `yaml:"schemas"`
	} `yaml:"components"`
}

func loadOpenAPI(t *testing.T) *openAPIDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "api", "openapi.yaml"))
	if err != nil {
		t.Fatalf("read openapi.yaml: %v", err)
	}
	var doc openAPIDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	return &doc
}

func specOperations(doc *openAPIDoc) map[string]map[string]any {
	out := map[string]map[string]any{}
	for path, item := range doc.Paths {
		for _, m := range httpMethods {
			if op, ok := item[m].(map[string]any); ok {
				out[strings.ToUpper(m)+" "+path] = op
			}
		}
	}
	return out
}

func TestOpenAPIRoutesMatchSpec(t *testing.T) {
	doc := loadOpenAPI(t)
	srv, _ := newTestAPIServer(t)

	routes := map[string]bool{"POST /mcp": true} // MCP is mounted as a raw handler
	for _, p := range srv.RoutePatterns() {
		routes[p] = true
	}
	ops := specOperations(doc)

	var missingInSpec, missingRoute []string
	for r := range routes {
		if _, ok := ops[r]; !ok {
			missingInSpec = append(missingInSpec, r)
		}
	}
	for o := range ops {
		if !routes[o] {
			missingRoute = append(missingRoute, o)
		}
	}
	sort.Strings(missingInSpec)
	sort.Strings(missingRoute)
	if len(missingInSpec) > 0 {
		t.Errorf("routes not documented in api/openapi.yaml:\n  %s", strings.Join(missingInSpec, "\n  "))
	}
	if len(missingRoute) > 0 {
		t.Errorf("documented operations without a registered route:\n  %s", strings.Join(missingRoute, "\n  "))
	}
}

// A reference to a schema that does not exist breaks generators and comparisons of the contract.
func TestOpenAPIReferencesResolve(t *testing.T) {
	doc := loadOpenAPI(t)
	var walk func(where string, v any)
	walk = func(where string, v any) {
		switch x := v.(type) {
		case map[string]any:
			if ref, ok := x["$ref"].(string); ok {
				name, isSchema := strings.CutPrefix(ref, "#/components/schemas/")
				if _, found := doc.Components.Schemas[name]; isSchema && !found {
					t.Errorf("%s: %s does not exist", where, ref)
				}
			}
			for k, c := range x {
				walk(where+"/"+k, c)
			}
		case []any:
			for _, c := range x {
				walk(where, c)
			}
		}
	}
	for path, item := range doc.Paths {
		walk(path, item)
	}
	for name, schema := range doc.Components.Schemas {
		walk(name, schema)
	}
}

var operationIDPattern = regexp.MustCompile(`^[a-z][A-Za-z0-9]+$`)

func TestOpenAPIOperationIDsAndResponses(t *testing.T) {
	doc := loadOpenAPI(t)
	seen := map[string]string{}
	for key, op := range specOperations(doc) {
		id, _ := op["operationId"].(string)
		if !operationIDPattern.MatchString(id) {
			t.Errorf("%s: operationId %q missing or not lowerCamelCase", key, id)
			continue
		}
		if prev, dup := seen[id]; dup {
			t.Errorf("operationId %q used by both %s and %s", id, prev, key)
		}
		seen[id] = key

		responses, _ := op["responses"].(map[string]any)
		has2xx := false
		for code, resp := range responses {
			if !strings.HasPrefix(code, "2") {
				continue
			}
			has2xx = true
			r, _ := resp.(map[string]any)
			if _, ok := r["description"]; !ok {
				t.Errorf("%s: response %s has no description", key, code)
			}
		}
		_, redirects := responses["302"]
		if !has2xx && !redirects {
			t.Errorf("%s: no 2xx response documented", key)
		}

		// Every write operation documents its request body so generated clients can
		// type it; only the listed action endpoints take no body at all.
		method := strings.SplitN(key, " ", 2)[0]
		if method == "POST" || method == "PUT" || method == "PATCH" {
			_, hasBody := op["requestBody"]
			if !hasBody && !bodylessWriteOperations[id] {
				t.Errorf("%s (%s): requestBody missing", key, id)
			}
			if hasBody && bodylessWriteOperations[id] {
				t.Errorf("%s (%s): listed as bodyless but documents a requestBody", key, id)
			}
		}
	}
}

// bodylessWriteOperations are POST actions that read no request body.
var bodylessWriteOperations = map[string]bool{
	"demoLogin": true, "logout": true, "createDevicePairing": true, "createElevationChallenge": true,
	"applyRules": true, "detectContracts": true, "triggerSync": true, "suggestCategory": true,
	"testNotificationChannel": true, "sendTestMail": true, "createPasswordResetLink": true, "refreshFxRates": true, "unlinkAccount": true,
}

// TestOpenAPIResponsesMatchDemoData calls every parameter-free GET operation against the
// deterministic demo dataset and validates the JSON against the documented 200 schema,
// rejecting undocumented properties so the generated mobile client never drifts.
func TestOpenAPIResponsesMatchDemoData(t *testing.T) {
	doc := loadOpenAPI(t)
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "contract-demo.db")
	st, err := store.Open(ctx, "sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	vault, _ := crypto.NewVault(demo.DemoMasterKey())
	summary, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbPath})
	if err != nil {
		t.Fatalf("seed demo: %v", err)
	}
	authSvc := auth.NewService(st, false, time.Hour)
	srv := NewServer(st, vault, authSvc, connector.NewSyncService(st, vault, connector.NewRegistry(), nil), nil, mcp.NewServer(st, authSvc, "test"), nil)
	srv.SetSystemInfo(SystemInfo{DemoMode: true, DemoSandbox: true})
	h := srv.Handler()

	_, cookie, err := authSvc.Login(ctx, demo.DemoEmail, demo.DemoPassword)
	if err != nil {
		t.Fatal(err)
	}
	ws := summary.PersonalWorkspaceID
	// Real data has gaps the demo seed fills: an account without a person and an
	// uncategorised expense must still match the documented schemas.
	if _, err := st.DB().ExecContext(ctx, `UPDATE accounts SET person_id = NULL WHERE id = (SELECT MIN(id) FROM accounts WHERE workspace_id = ?)`, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().ExecContext(ctx, `UPDATE transactions SET category_id = NULL WHERE id = (SELECT MIN(id) FROM transactions WHERE workspace_id = ? AND amount_minor < 0)`, ws); err != nil {
		t.Fatal(err)
	}
	conns, _ := st.ListConnections(ctx, ws)
	channels, _ := st.ListNotificationChannelsForUser(ctx, summary.UserID)
	offer, err := authSvc.CreatePairing(ctx, summary.UserID)
	if err != nil {
		t.Fatal(err)
	}
	view := &domain.CombinedView{UserID: summary.UserID, TargetCurrency: "EUR", SourceIDs: []string{ws, demo.DemoSamWorkspaceID()}}
	if err := st.SaveCombinedView(ctx, view); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{
		"{viewId}":       view.ID,
		"{workspaceId}":  ws,
		"{connectionId}": conns[0].ID,
		"{channelId}":    channels[0].ID,
		"{pairingId}":    offer.Pairing.ID,
	}
	skip := map[string]bool{
		"GET /api/v1/connections/enable-banking/callback":                        true, // browser redirect, not JSON
		"GET /api/v1/auth/oidc/login":                                            true, // browser redirect
		"GET /api/v1/auth/oidc/callback":                                         true, // browser redirect
		"GET /api/v1/workspaces/{workspaceId}/export/transactions.csv":           true, // text/csv
		"GET /api/v1/workspaces/{workspaceId}/connections/enable-banking/aspsps": true, // needs a configured app outside sandbox
		"GET /api/v1/bank-logos/{key}":                                           true, // binary image
		"GET /api/v1/merchant-logos/{key}":                                       true, // binary image
	}

	checked := 0
	for key, op := range specOperations(doc) {
		if !strings.HasPrefix(key, "GET ") || skip[key] {
			continue
		}
		path := strings.TrimPrefix(key, "GET ")
		for k, v := range ids {
			path = strings.ReplaceAll(path, k, v)
		}
		if strings.Contains(path, "{") {
			t.Errorf("%s: no fixture id for path parameter", key)
			continue
		}
		schema := responseSchema(op, "200")
		if schema == nil {
			t.Errorf("%s: 200 response has no application/json schema", key)
			continue
		}
		rec := doJSONReq(t, h, http.MethodGet, path, nil, cookie, "")
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d: %s", key, rec.Code, rec.Body.String())
			continue
		}
		var body any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Errorf("%s: invalid JSON: %v", key, err)
			continue
		}
		v := &schemaValidator{doc: doc}
		v.validate(schema, body, "$")
		for _, e := range v.errs {
			t.Errorf("%s: %s", key, e)
		}
		checked++
	}
	if checked < 30 {
		t.Fatalf("only %d GET operations validated; expected the full read surface", checked)
	}
}

func responseSchema(op map[string]any, code string) any {
	responses, _ := op["responses"].(map[string]any)
	resp, _ := responses[code].(map[string]any)
	content, _ := resp["content"].(map[string]any)
	media, _ := content["application/json"].(map[string]any)
	if media == nil {
		return nil
	}
	return media["schema"]
}

// schemaValidator implements the subset of JSON Schema used by api/openapi.yaml:
// $ref, type (incl. ["x","null"]), properties, required, items, enum, additionalProperties.
type schemaValidator struct {
	doc  *openAPIDoc
	errs []string
}

func (v *schemaValidator) fail(path, format string, args ...any) {
	v.errs = append(v.errs, path+": "+fmt.Sprintf(format, args...))
}

func (v *schemaValidator) resolve(schema any) map[string]any {
	s, _ := schema.(map[string]any)
	for s != nil {
		ref, ok := s["$ref"].(string)
		if !ok {
			return s
		}
		name := strings.TrimPrefix(ref, "#/components/schemas/")
		s, _ = v.doc.Components.Schemas[name].(map[string]any)
		if s == nil {
			v.fail("$ref", "unresolvable %s", ref)
		}
	}
	return s
}

func (v *schemaValidator) validate(schema, value any, path string) {
	s := v.resolve(schema)
	if s == nil {
		return
	}
	if allOf, ok := s["allOf"].([]any); ok {
		for _, sub := range allOf {
			v.validate(sub, value, path)
		}
		return
	}
	types := schemaTypes(s)
	if len(types) > 0 && !typeMatches(types, value) {
		v.fail(path, "type %T does not match %v", value, types)
		return
	}
	if enum, ok := s["enum"].([]any); ok && value != nil {
		found := false
		for _, e := range enum {
			if fmt.Sprint(e) == fmt.Sprint(value) {
				found = true
			}
		}
		if !found {
			v.fail(path, "value %v not in enum %v", value, enum)
		}
	}
	switch val := value.(type) {
	case map[string]any:
		props, _ := s["properties"].(map[string]any)
		if req, ok := s["required"].([]any); ok {
			for _, r := range req {
				if _, present := val[fmt.Sprint(r)]; !present {
					v.fail(path, "missing required property %q", r)
				}
			}
		}
		addl, hasAddl := s["additionalProperties"]
		for k, child := range val {
			if ps, ok := props[k]; ok {
				v.validate(ps, child, path+"."+k)
				continue
			}
			if hasAddl {
				if as, ok := addl.(map[string]any); ok {
					v.validate(as, child, path+"."+k)
				}
				continue
			}
			if props != nil {
				v.fail(path, "undocumented property %q", k)
			}
		}
	case []any:
		if items, ok := s["items"]; ok {
			for i, item := range val {
				v.validate(items, item, fmt.Sprintf("%s[%d]", path, i))
			}
		}
	}
}

func schemaTypes(s map[string]any) []string {
	switch t := s["type"].(type) {
	case string:
		return []string{t}
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			out = append(out, fmt.Sprint(x))
		}
		return out
	}
	return nil
}

func typeMatches(types []string, value any) bool {
	for _, t := range types {
		switch t {
		case "null":
			if value == nil {
				return true
			}
		case "object":
			if _, ok := value.(map[string]any); ok {
				return true
			}
		case "array":
			if _, ok := value.([]any); ok {
				return true
			}
		case "string":
			if _, ok := value.(string); ok {
				return true
			}
		case "boolean":
			if _, ok := value.(bool); ok {
				return true
			}
		case "integer":
			if f, ok := value.(float64); ok && f == float64(int64(f)) {
				return true
			}
		case "number":
			if _, ok := value.(float64); ok {
				return true
			}
		}
	}
	return false
}
