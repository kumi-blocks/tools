package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/kumi-blocks/libs/kumi-auth/go/auth"
	"github.com/kumi-blocks/libs/kumi-core/go/errs"
	"github.com/kumi-blocks/libs/kumi-core/go/ids"
	"github.com/kumi-blocks/libs/kumi-openapi/go/apierr"
	"github.com/kumi-blocks/libs/kumi-tenancy/go/tenancy"
	"github.com/kumi-blocks/libs/kumi-testkit/go/authtest"
	"github.com/kumi-blocks/libs/kumi-testkit/go/tenanttest"
	"github.com/kumi-blocks/tools/examples/service-go/internal/errcodes"
)

const committedSpec = "../../api/openapi/exemplo.v1.yaml"

var update = flag.Bool("update", false, "rewrite the committed OpenAPI document from the code")

const tenantID = "6f1c1f7e-3c55-4f8a-9d55-3a7a2f6b0c11"

type fakeAccounts struct{}

func (fakeAccounts) FindBalance(_ context.Context, id string) (int64, error) {
	if id != "a" {
		return 0, errs.Newf(errcodes.AccountNotFound, "account %s does not exist", id)
	}
	return 100, nil
}

func (fakeAccounts) Transfer(_ context.Context, from, _ string, amount int64) error {
	if amount > 100 {
		return errs.Newf(errcodes.InsufficientFunds, "account %s has 100, needs %d", from, amount)
	}
	return nil
}

func newRouter(t *testing.T, docsMode string) http.Handler {
	t.Helper()
	id, err := ids.Parse(tenantID)
	if err != nil {
		t.Fatal(err)
	}
	tenants := tenanttest.NewFixture("exemplo", 0)
	tenants.AddTenant(tenancy.Tenant{ID: id})
	resolver, err := tenants.BuildGate()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(RouterConfig{
		Verifier: authtest.NewVerifier(), Resolver: resolver, Logger: slog.New(slog.DiscardHandler),
		DocsMode: docsMode, Accounts: fakeAccounts{},
	})
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func send(t *testing.T, h http.Handler, method, path, body string, header http.Header, scopes ...string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header[k] = v
	}
	if scopes != nil {
		tid, err := ids.Parse(tenantID)
		if err != nil {
			t.Fatal(err)
		}
		authtest.SetToken(req, tid, scopes...)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestCommittedSpecIsWhatTheCodeServes(t *testing.T) {
	spec, err := ExportSpec()
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(committedSpec, spec, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	committed, err := os.ReadFile(committedSpec)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(spec, committed) {
		t.Fatalf("%s is out of date: run go test ./internal/httpapi -run TestCommittedSpec -update and commit", committedSpec)
	}
	again, err := ExportSpec()
	if err != nil || !bytes.Equal(spec, again) {
		t.Fatal("the export is not deterministic")
	}
}

func TestRoutePolicyComesFromTheGeneratedSpec(t *testing.T) {
	spec, err := ExportSpec()
	if err != nil {
		t.Fatal(err)
	}
	policy, err := auth.NewRoutePolicyFromOpenAPI(spec, SecurityScheme)
	if err != nil {
		t.Fatal(err)
	}
	if got := policy.ListPatterns(); !slices.Equal(got, []string{"GET /v1/accounts/{account_id}", "POST /v1/transfers"}) {
		t.Errorf("patterns = %v", got)
	}
	if got := policy.ListPermissions(); !slices.Equal(got, []auth.Permission{"exemplo:accounts:read", "exemplo:transfers:write"}) {
		t.Errorf("permissions = %v", got)
	}
}

// TestEveryAnsweredCodeIsDeclared drives each route through the real chain (kumi-auth, tenancy, huma) and fails when
// a route answers a code its operation does not declare, or when a catalog code is declared by no route.
func TestEveryAnsweredCodeIsDeclared(t *testing.T) {
	recorder := apierr.NewRecorder()
	h := recorder.Wrap(newRouter(t, DocsOff))
	idem := http.Header{"Idempotency-Key": {"k1"}}
	cases := []struct {
		name, method, path, body string
		header                   http.Header
		scopes                   []string
		status                   int
		code                     string
	}{
		{"no token", "GET", "/v1/accounts/a", "", nil, nil, 401, "KUMI-0002"},
		{"wrong scope", "GET", "/v1/accounts/a", "", nil, []string{"exemplo:transfers:write"}, 403, "KUMI-0004"},
		{"read", "GET", "/v1/accounts/a", "", nil, []string{"exemplo:accounts:read"}, 200, ""},
		{"unknown account", "GET", "/v1/accounts/z", "", nil, []string{"exemplo:accounts:read"}, 404, "EXEMPLO-0002"},
		{"transfer", "POST", "/v1/transfers", `{"from":"a","to":"b","amount":5}`, idem, []string{"exemplo:transfers:write"}, 201, ""},
		{"insufficient funds", "POST", "/v1/transfers", `{"from":"a","to":"b","amount":500}`, idem, []string{"exemplo:transfers:write"}, 422, "EXEMPLO-0001"},
		{"unknown field", "POST", "/v1/transfers", `{"from":"a","to":"b","amount":5,"fee":1}`, idem, []string{"exemplo:transfers:write"}, 400, "KUMI-0001"},
		{"no idempotency key", "POST", "/v1/transfers", `{"from":"a","to":"b","amount":5}`, nil, []string{"exemplo:transfers:write"}, 400, "KUMI-0001"},
	}
	for _, c := range cases {
		status, body := send(t, h, c.method, c.path, c.body, c.header, c.scopes...)
		if status != c.status || (c.code != "" && body["code"] != c.code) {
			t.Errorf("%s: status %d code %v, want %d %s", c.name, status, body["code"], c.status, c.code)
		}
	}

	spec, err := ExportSpec()
	if err != nil {
		t.Fatal(err)
	}
	undeclared, err := recorder.FindUndeclared(spec)
	if err != nil || len(undeclared) > 0 {
		t.Errorf("codes answered but not declared: %v %v", undeclared, err)
	}
	undocumented, err := apierr.FindUndocumented(spec, errcodes.ListCatalog()...)
	if err != nil || len(undocumented) > 0 {
		t.Errorf("catalog codes no route declares: %v %v", undocumented, err)
	}
}

func TestDocsServeTheGeneratedSpec(t *testing.T) {
	spec, err := ExportSpec()
	if err != nil {
		t.Fatal(err)
	}
	public := newRouter(t, DocsPublic)
	rec := httptest.NewRecorder()
	public.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/docs/openapi.yaml", nil))
	if body, _ := io.ReadAll(rec.Body); rec.Code != 200 || !bytes.Equal(body, bytes.TrimSpace(spec)) {
		t.Errorf("public docs: status %d, served spec differs", rec.Code)
	}

	protected := newRouter(t, DocsProtected)
	if status, body := send(t, protected, "GET", "/v1/docs/", "", nil); status != 401 || body["code"] != "KUMI-0002" {
		t.Errorf("protected docs without token: %d %v", status, body)
	}
	if status, _ := send(t, protected, "GET", "/v1/docs/", "", nil, "any:scope:read"); status != 200 {
		t.Errorf("protected docs with token: %d", status)
	}

	off := newRouter(t, DocsOff)
	if status, _ := send(t, off, "GET", "/v1/docs/", "", nil); status != 404 {
		t.Errorf("docs off: %d", status)
	}
}
