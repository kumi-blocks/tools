//go:build e2e

package e2e

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"
)

const (
	platformScopes      = "hashira:tenants:read hashira:tenants:write"
	readyTimeout        = 3 * time.Minute
	propagateTimeout    = 90 * time.Second
	pollEvery           = time.Second
	releaseTimeout      = time.Minute
	defaultUncontract   = "01990000-0000-7000-8000-00000000000c"
	sourceKagi          = "kagi"
	sourceDevIssuer     = "dev-issuer"
	defaultKagiClientID = "01990000-0000-7000-8000-000000000001.e2e"
	defaultKagiSecret   = "dev-platform-e2e"
)

type config struct {
	edgeURL            string
	hashiraURL         string
	issuerURL          string
	grafanaURL         string
	caFile             string
	uncontractedTenant string
	tokenSource        string
	kagiPlatform       clientCredentials
}

func readEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// readIssuerPort is the default port of the token issuer on KUMI_DEV_HOST: Kagi's auth API or the dev-issuer.
func readIssuerPort(source string) (string, error) {
	switch source {
	case sourceKagi:
		return "8110", nil
	case sourceDevIssuer:
		return "8085", nil
	default:
		return "", fmt.Errorf("KUMI_E2E_TOKEN_SOURCE=%q: use %s or %s", source, sourceKagi, sourceDevIssuer)
	}
}

func readConfig() (config, error) {
	host := os.Getenv("KUMI_DEV_HOST")
	readURL := func(key, scheme, port string) (string, error) {
		if v := os.Getenv(key); v != "" {
			return v, nil
		}
		if host == "" {
			return "", fmt.Errorf("set KUMI_DEV_HOST or %s", key)
		}
		return scheme + "://" + net.JoinHostPort(host, port), nil
	}
	var cfg config
	var errs []error
	cfg.tokenSource = readEnv("KUMI_E2E_TOKEN_SOURCE", sourceKagi)
	cfg.kagiPlatform = clientCredentials{
		id:     readEnv("KUMI_E2E_KAGI_CLIENT_ID", defaultKagiClientID),
		secret: readEnv("KUMI_E2E_KAGI_CLIENT_SECRET", defaultKagiSecret),
	}
	issuerPort, err := readIssuerPort(cfg.tokenSource)
	errs = append(errs, err)
	cfg.edgeURL, err = readURL("KUMI_E2E_EDGE_URL", "https", "8443")
	errs = append(errs, err)
	cfg.hashiraURL, err = readURL("KUMI_E2E_HASHIRA_URL", "http", "8100")
	errs = append(errs, err)
	cfg.issuerURL, err = readURL("KUMI_E2E_ISSUER_URL", "http", issuerPort)
	errs = append(errs, err)
	cfg.grafanaURL, err = readURL("KUMI_E2E_GRAFANA_URL", "http", "3000")
	errs = append(errs, err)
	cfg.caFile = os.Getenv("KUMI_E2E_CA_FILE")
	cfg.uncontractedTenant = defaultUncontract
	if v, ok := os.LookupEnv("KUMI_E2E_UNCONTRACTED_TENANT"); ok {
		cfg.uncontractedTenant = v
	}
	return cfg, errors.Join(errs...)
}

// fixtureTenant is a tenant the suite keeps in Hashira across runs. Each run puts it back in the wanted
// state first, so a run that died half-way does not break the next one.
type fixtureTenant struct {
	name         string
	slug         string
	entitlements entitlements
}

var (
	standardPlan = entitlements{Modules: []string{"kura"}, RateLimit: rateLimit{Plan: "standard", RequestsPerSecond: 50, Burst: 100}}
	tinyPlan     = entitlements{Modules: []string{"kura"}, RateLimit: rateLimit{Plan: "e2e-tiny", RequestsPerSecond: 1, Burst: 1}}

	alphaFixture     = fixtureTenant{name: "e2e-alpha", slug: "e2e_alpha", entitlements: standardPlan}
	betaFixture      = fixtureTenant{name: "e2e-beta", slug: "e2e_beta", entitlements: standardPlan}
	quotaFixture     = fixtureTenant{name: "e2e-quota", slug: "e2e_quota", entitlements: tinyPlan}
	suspendedFixture = fixtureTenant{name: "e2e-suspended", slug: "e2e_suspended", entitlements: standardPlan}
)

type environment struct {
	cfg     config
	edge    *http.Client
	plain   *http.Client
	tokens  tokenSource
	hashira hashira
	tenants map[string]tenant
}

var env environment

func TestMain(m *testing.M) {
	if err := setUp(); err != nil {
		fmt.Fprintln(os.Stderr, "e2e setup failed:", err)
		os.Exit(1)
	}
	code := m.Run()
	ctx, cancel := context.WithTimeout(context.Background(), releaseTimeout)
	err := env.tokens.release(ctx)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e cleanup failed:", err)
		code = max(code, 1)
	}
	os.Exit(code)
}

func buildTokenSource(cfg config, client *http.Client) tokenSource {
	if cfg.tokenSource == sourceDevIssuer {
		return devIssuer{baseURL: cfg.issuerURL, client: client}
	}
	return newKagi(cfg.issuerURL, client, cfg.kagiPlatform)
}

func setUp() error {
	cfg, err := readConfig()
	if err != nil {
		return err
	}
	edge, err := buildEdgeClient(cfg.caFile)
	if err != nil {
		return err
	}
	plain := &http.Client{Timeout: 15 * time.Second}
	tokens := buildTokenSource(cfg, plain)
	ctx, cancel := context.WithTimeout(context.Background(), readyTimeout)
	defer cancel()
	fmt.Printf("token source %s\n", cfg.tokenSource)
	platformToken, err := tokens.issuePlatformToken(ctx, "hashira", platformScopes)
	if err != nil {
		return err
	}
	env = environment{cfg: cfg, edge: edge, plain: plain, tokens: tokens, hashira: hashira{baseURL: cfg.hashiraURL, client: plain, token: platformToken}, tenants: map[string]tenant{}}
	for _, f := range []fixtureTenant{alphaFixture, betaFixture, quotaFixture, suspendedFixture} {
		t, err := ensureTenant(ctx, f)
		if err != nil {
			return err
		}
		env.tenants[f.name] = t
		fmt.Printf("tenant %s = %s (provisioning %s)\n", f.name, t.ID, t.Provisioning.Status)
	}
	return nil
}

func ensureTenant(ctx context.Context, f fixtureTenant) (tenant, error) {
	t, found, err := env.hashira.findTenant(ctx, f.name)
	if err != nil {
		return tenant{}, err
	}
	if !found {
		if t, err = env.hashira.createTenant(ctx, f.name, f.slug, f.entitlements); err != nil {
			return tenant{}, err
		}
	}
	if t.Status != "active" {
		if err := env.hashira.updateStatus(ctx, t.ID, "active"); err != nil {
			return tenant{}, err
		}
	}
	if !equalEntitlements(t.Entitlements, f.entitlements) {
		if err := env.hashira.updateEntitlements(ctx, t.ID, f.entitlements); err != nil {
			return tenant{}, err
		}
	}
	return waitProvisioned(ctx, t.ID)
}

func equalEntitlements(a, b entitlements) bool {
	return slices.Equal(a.Modules, b.Modules) && a.RateLimit == b.RateLimit
}

func waitProvisioned(ctx context.Context, id string) (tenant, error) {
	for {
		t, err := env.hashira.getTenant(ctx, id)
		if err != nil {
			return tenant{}, err
		}
		switch t.Provisioning.Status {
		case "ready", "":
			return t, nil
		case "failed":
			return tenant{}, fmt.Errorf("tenant %s provisioning failed at %s: %s", t.Name, t.Provisioning.Step, t.Provisioning.Error)
		}
		select {
		case <-ctx.Done():
			return tenant{}, fmt.Errorf("tenant %s not provisioned: %w", t.Name, ctx.Err())
		case <-time.After(pollEvery):
		}
	}
}

// waitFor retries check until it returns nil or the timeout passes, and fails the test with the last error.
func waitFor(t *testing.T, what string, timeout time.Duration, check func() error) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		err := check()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: not true after %s: %v", what, timeout, err)
		}
		time.Sleep(pollEvery)
	}
}

func issueToken(t *testing.T, tenantID string, scopes ...string) string {
	t.Helper()
	token, err := env.tokens.issueTenantToken(t.Context(), tenantID, scopes...)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func callEdge(t *testing.T, r request) response {
	t.Helper()
	r.url = env.cfg.edgeURL + r.url
	resp, err := doRequest(t.Context(), env.edge, r)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}
