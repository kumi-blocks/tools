//go:build e2e

package e2e

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	ledgersPath    = "/ledger/v1/ledgers"
	ledgerRead     = "ledger:ledgers:read"
	ledgerWrite    = "ledger:ledgers:write"
	suspendTimeout = 15 * time.Second
	quotaAttempts  = 8
)

type ledger struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version int    `json:"version"`
}

func expectProblem(t *testing.T, resp response, status int, code string) problem {
	t.Helper()
	p := resp.decodeProblem()
	if resp.status != status || p.Code != code {
		t.Fatalf("want %d %s, got %s", status, code, resp.describe())
	}
	if ct := resp.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("content type = %q, want application/problem+json", ct)
	}
	return p
}

// waitTenantReachable waits for the edge and Kura to accept the tenant: a tenant new in Hashira needs the
// verifiers to fetch the JWKS again and Kura to resolve its placement.
func waitTenantReachable(t *testing.T, token string) {
	t.Helper()
	waitFor(t, "tenant reachable through the edge", propagateTimeout, func() error {
		resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath + "?limit=1", token: token})
		if resp.status != http.StatusOK {
			return fmt.Errorf("%s", resp.describe())
		}
		return nil
	})
}

func createLedger(t *testing.T, token, name string, tr trace) (ledger, response) {
	t.Helper()
	headers := map[string]string{"Idempotency-Key": newIdempotencyKey()}
	if tr.id != "" {
		headers["traceparent"] = tr.header
	}
	resp := callEdge(t, request{method: http.MethodPost, url: ledgersPath, token: token, body: map[string]string{"name": name}, headers: headers})
	if resp.status != http.StatusCreated {
		t.Fatalf("create ledger: %s", resp.describe())
	}
	l, err := decodeJSON[ledger](resp)
	if err != nil {
		t.Fatal(err)
	}
	return l, resp
}

// waitLedgerVisible reads the ledger back with min_version, retrying while the projection catches up.
func waitLedgerVisible(t *testing.T, token string, l ledger) {
	t.Helper()
	waitFor(t, "ledger "+l.ID+" readable by its tenant", propagateTimeout, func() error {
		resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath + "/" + l.ID + "?min_version=" + strconv.Itoa(l.Version), token: token})
		if resp.status != http.StatusOK {
			return fmt.Errorf("%s", resp.describe())
		}
		return nil
	})
}

func listLedgerIDs(t *testing.T, token string) []string {
	t.Helper()
	resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath + "?limit=200", token: token})
	if resp.status != http.StatusOK {
		t.Fatalf("list ledgers: %s", resp.describe())
	}
	page, err := decodeJSON[struct {
		Data []ledger `json:"data"`
	}](resp)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(page.Data))
	for _, l := range page.Data {
		ids = append(ids, l.ID)
	}
	return ids
}

func TestEachTenantSeesOnlyItsOwnData(t *testing.T) {
	alpha, beta := env.tenants[alphaFixture.name], env.tenants[betaFixture.name]
	alphaToken := issueToken(t, alpha.ID, ledgerRead, ledgerWrite)
	betaToken := issueToken(t, beta.ID, ledgerRead, ledgerWrite)
	waitTenantReachable(t, alphaToken)
	waitTenantReachable(t, betaToken)

	run := newRandomHex(4)
	alphaLedger, _ := createLedger(t, alphaToken, "e2e-alpha-"+run, trace{})
	betaLedger, _ := createLedger(t, betaToken, "e2e-beta-"+run, trace{})
	waitLedgerVisible(t, alphaToken, alphaLedger)
	waitLedgerVisible(t, betaToken, betaLedger)
	t.Logf("alpha created ledger %s, beta created ledger %s; each reads its own", alphaLedger.ID, betaLedger.ID)

	for _, c := range []struct {
		reader, owner string
		token         string
		other         ledger
	}{
		{"beta", "alpha", betaToken, alphaLedger},
		{"alpha", "beta", alphaToken, betaLedger},
	} {
		resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath + "/" + c.other.ID, token: c.token})
		if resp.status != http.StatusNotFound {
			t.Fatalf("%s reading %s's ledger: want 404, got %s", c.reader, c.owner, resp.describe())
		}
		for _, id := range listLedgerIDs(t, c.token) {
			if id == c.other.ID {
				t.Fatalf("%s lists %s's ledger %s", c.reader, c.owner, id)
			}
		}
		t.Logf("%s gets 404 for %s's ledger and does not list it", c.reader, c.owner)
	}
}

func TestTenantAndTraceCrossTheStack(t *testing.T) {
	alpha := env.tenants[alphaFixture.name]
	token := issueToken(t, alpha.ID, ledgerRead, ledgerWrite)
	waitTenantReachable(t, token)

	tr := newTrace()
	l, resp := createLedger(t, token, "e2e-trace-"+newRandomHex(4), tr)
	if resp.header.Get("RateLimit") == "" || resp.header.Get("RateLimit-Policy") == "" {
		t.Fatalf("201 without the edge's RateLimit headers: %v", resp.header)
	}
	t.Logf("ledger %s created with trace %s; edge RateLimit-Policy %q", l.ID, tr.id, resp.header.Get("RateLimit-Policy"))

	waitFor(t, "trace "+tr.id+" in Tempo with Kura's request and its event tagged with the tenant", propagateTimeout, func() error {
		spans, err := fetchTrace(t.Context(), env.plain, env.cfg.grafanaURL, tr.id)
		if err != nil {
			return err
		}
		var handled, published bool
		for _, s := range spans {
			if s.service == "core-kura" && s.name == "POST /v1/ledgers" {
				handled = true
			}
			if s.service == "core-kura" && strings.HasPrefix(s.name, "publish kura.ledger.v1") && s.attrs["kumi.tenant_id"] == alpha.ID {
				published = true
			}
		}
		if !handled || !published {
			return fmt.Errorf("%d spans, kura request %t, event of tenant %t", len(spans), handled, published)
		}
		return nil
	})
	t.Logf("trace %s holds Kura's POST /v1/ledgers and the kura.ledger.v1 publish with kumi.tenant_id=%s", tr.id, alpha.ID)
}

func TestRequestWithoutTokenIsUnauthenticated(t *testing.T) {
	tr := newTrace()
	resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath, headers: map[string]string{"traceparent": tr.header}})
	p := expectProblem(t, resp, http.StatusUnauthorized, "KUMI-0002")
	if !strings.HasPrefix(resp.header.Get("WWW-Authenticate"), "Bearer") {
		t.Fatalf("WWW-Authenticate = %q", resp.header.Get("WWW-Authenticate"))
	}
	if p.TraceID != tr.id {
		t.Fatalf("problem trace_id = %q, want the client's %s", p.TraceID, tr.id)
	}
	t.Logf("no token: 401 %s, trace_id echoed", p.Code)

	resp = callEdge(t, request{method: http.MethodGet, url: ledgersPath, token: "not-a-jwt"})
	p = expectProblem(t, resp, http.StatusUnauthorized, "KUMI-0002")
	t.Logf("malformed token: 401 %s", p.Code)
}

func TestMissingScopeIsForbidden(t *testing.T) {
	alpha := env.tenants[alphaFixture.name]
	token := issueToken(t, alpha.ID, "ledger:assets:read")
	waitFor(t, "edge answers the scope check", propagateTimeout, func() error {
		resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath, token: token})
		if resp.status != http.StatusForbidden {
			return fmt.Errorf("%s", resp.describe())
		}
		return nil
	})
	resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath, token: token})
	p := expectProblem(t, resp, http.StatusForbidden, "KUMI-0004")
	t.Logf("token without %s: 403 %s (%s)", ledgerRead, p.Code, p.Detail)
}

func TestModuleNotContractedIsForbidden(t *testing.T) {
	if env.cfg.uncontractedTenant == "" {
		t.Skip("KUMI_E2E_UNCONTRACTED_TENANT is empty")
	}
	token := issueToken(t, env.cfg.uncontractedTenant, ledgerRead)
	resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath, token: token})
	p := expectProblem(t, resp, http.StatusForbidden, "KUMI-0003")
	t.Logf("tenant %s without kura contracted: 403 %s (%s)", env.cfg.uncontractedTenant, p.Code, p.Detail)
}

func TestQuotaExceededIsRateLimited(t *testing.T) {
	quota, alpha := env.tenants[quotaFixture.name], env.tenants[alphaFixture.name]
	quotaToken := issueToken(t, quota.ID, ledgerRead)
	alphaToken := issueToken(t, alpha.ID, ledgerRead)
	waitFor(t, "quota tenant reachable", propagateTimeout, func() error {
		resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath + "?limit=1", token: quotaToken})
		if resp.status != http.StatusOK && resp.status != http.StatusTooManyRequests {
			return fmt.Errorf("%s", resp.describe())
		}
		return nil
	})

	var limited response
	for range quotaAttempts {
		resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath + "?limit=1", token: quotaToken})
		if resp.status == http.StatusTooManyRequests {
			limited = resp
			break
		}
		if resp.status != http.StatusOK {
			t.Fatalf("quota tenant: %s", resp.describe())
		}
	}
	if limited.status == 0 {
		t.Fatalf("%d requests at once on a %d/s plan were never limited", quotaAttempts, tinyPlan.RateLimit.RequestsPerSecond)
	}
	p := expectProblem(t, limited, http.StatusTooManyRequests, "KUMI-0012")
	if limited.header.Get("Retry-After") == "" {
		t.Fatalf("429 without Retry-After: %v", limited.header)
	}
	t.Logf("tenant on plan %s: 429 %s, Retry-After %s", tinyPlan.RateLimit.Plan, p.Code, limited.header.Get("Retry-After"))

	resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath + "?limit=1", token: alphaToken})
	if resp.status != http.StatusOK {
		t.Fatalf("alpha while the quota tenant is limited: %s", resp.describe())
	}
	t.Log("alpha still gets 200 while the quota tenant is limited")
}

func TestSuspendedTenantIsRefused(t *testing.T) {
	suspended := env.tenants[suspendedFixture.name]
	token := issueToken(t, suspended.ID, ledgerRead)
	waitTenantReachable(t, token)

	if err := env.hashira.updateStatus(t.Context(), suspended.ID, "suspended"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := env.hashira.updateStatus(ctx, suspended.ID, "active"); err != nil {
			t.Errorf("reactivate %s: %v", suspended.Name, err)
		}
	})
	start := time.Now()
	waitFor(t, "suspension reaches the edge", suspendTimeout, func() error {
		resp := callEdge(t, request{method: http.MethodGet, url: ledgersPath + "?limit=1", token: token})
		if p := resp.decodeProblem(); resp.status != http.StatusUnauthorized || p.Code != "KUMI-0013" {
			return fmt.Errorf("%s", resp.describe())
		}
		return nil
	})
	t.Logf("suspended in Hashira: edge answers 401 KUMI-0013 after %s", time.Since(start).Round(10*time.Millisecond))
}

func TestPathOutsideABlockIsNotFound(t *testing.T) {
	resp := callEdge(t, request{method: http.MethodGet, url: "/nope/v1/things"})
	p := expectProblem(t, resp, http.StatusNotFound, "KUMI-0005")
	t.Logf("path outside a block: 404 %s", p.Code)
}
