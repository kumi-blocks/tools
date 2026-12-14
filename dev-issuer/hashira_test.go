package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const hashiraTenant = "01a275d6-fe36-7605-a3b1-ec78989f5427"

type fakeHashira struct {
	healthy   atomic.Bool
	issuerURL atomic.Value
	server    *httptest.Server
}

// startFakeHashira verifies each call with the issuer's served JWKS, like the real Hashira, so the two
// depend on each other the way they do in the dev environment.
func startFakeHashira(t *testing.T) *fakeHashira {
	t.Helper()
	f := &fakeHashira{}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !f.healthy.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if !f.verifyBearer(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("cursor") == "" {
			_, _ = io.WriteString(w, `{"data":[{"id":"`+hashiraTenant+`"}],"page":{"has_more":true,"next_cursor":"c2"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"01990000-0000-7000-8000-00000000000a"}],"page":{"has_more":false}}`)
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeHashira) verifyBearer(r *http.Request) bool {
	token, err := jwt.ParseSigned(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), []jose.SignatureAlgorithm{jose.EdDSA})
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.issuerURL.Load().(string)+jwksPath, nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	var jwks jose.JSONWebKeySet
	if json.NewDecoder(resp.Body).Decode(&jwks) != nil {
		return false
	}
	keys := jwks.Key(token.Headers[0].KeyID)
	var claims struct {
		jwt.Claims
		TID   string `json:"tid"`
		Scope string `json:"scope"`
	}
	if len(keys) != 1 || token.Claims(keys[0].Key, &claims) != nil {
		return false
	}
	return claims.TID == defaultPlatform && claims.Scope == hashiraTenantsScope && claims.Audience.Contains(hashiraAudience)
}

func startIssuerWithHashira(t *testing.T, hashira *fakeHashira) (settings, signingKey, *httptest.Server) {
	t.Helper()
	s := settings{seed: defaultSeed, issuer: defaultIssuer, audience: defaultAudience, platformTenant: defaultPlatform, tenants: listTenants(defaultTenants, defaultPlatform)}
	key := deriveKey(s.seed)
	s.hashira = newHashiraTenants(hashira.server.URL, s, key, slog.New(slog.DiscardHandler))
	server := httptest.NewServer(newHandler(s, key))
	t.Cleanup(server.Close)
	hashira.issuerURL.Store(server.URL)
	return s, key, server
}

func fetchKeyIDs(t *testing.T, issuerURL string) []string {
	t.Helper()
	client := &http.Client{Timeout: 500 * time.Millisecond}
	resp, err := client.Get(issuerURL + jwksPath)
	if err != nil {
		t.Fatalf("JWKS must answer without waiting on Hashira: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var jwks jose.JSONWebKeySet
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(jwks.Keys))
	for _, k := range jwks.Keys {
		ids = append(ids, k.KeyID)
	}
	return ids
}

func TestColdStartWithHashiraRecoversWithoutBlockingTheJWKS(t *testing.T) {
	hashira := startFakeHashira(t)
	hashira.healthy.Store(true)
	s, _, issuer := startIssuerWithHashira(t, hashira)

	ids := fetchKeyIDs(t, issuer.URL)
	if !slices.Contains(ids, defaultPlatform+"-v1") || slices.Contains(ids, hashiraTenant+"-v1") {
		t.Fatalf("cold JWKS = %v, want the configured tenants only", ids)
	}
	if err := s.hashira.refreshTenants(t.Context()); err != nil {
		t.Fatalf("refresh while Hashira verifies with this JWKS: %v", err)
	}
	if ids := fetchKeyIDs(t, issuer.URL); !slices.Contains(ids, hashiraTenant+"-v1") {
		t.Fatalf("JWKS after refresh = %v", ids)
	}
}

func TestRefreshLoopRecoversWhenHashiraComesUpLater(t *testing.T) {
	hashira := startFakeHashira(t)
	s, _, issuer := startIssuerWithHashira(t, hashira)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go s.hashira.refreshLoop(ctx, 20*time.Millisecond)

	if ids := fetchKeyIDs(t, issuer.URL); !slices.Contains(ids, defaultPlatform+"-v1") {
		t.Fatalf("JWKS with Hashira down = %v", ids)
	}
	hashira.healthy.Store(true)
	deadline := time.Now().Add(5 * time.Second)
	for !slices.Contains(fetchKeyIDs(t, issuer.URL), hashiraTenant+"-v1") {
		if time.Now().After(deadline) {
			t.Fatal("hashira tenant never reached the JWKS after Hashira came up")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestHashiraOutageKeepsTheLastTenants(t *testing.T) {
	hashira := startFakeHashira(t)
	hashira.healthy.Store(true)
	s, _, _ := startIssuerWithHashira(t, hashira)
	if err := s.hashira.refreshTenants(t.Context()); err != nil {
		t.Fatal(err)
	}
	hashira.healthy.Store(false)
	if err := s.hashira.refreshTenants(t.Context()); err == nil {
		t.Fatal("want an error while Hashira is down")
	}
	if tenants := s.listKnownTenants(); len(tenants) != 4 || tenants[3] != hashiraTenant {
		t.Fatalf("tenants = %v", tenants)
	}
}

func TestWithoutHashiraOnlyConfiguredTenants(t *testing.T) {
	s := settings{tenants: listTenants(defaultTenants, defaultPlatform)}
	if tenants := s.listKnownTenants(); len(tenants) != 3 {
		t.Fatalf("tenants = %v", tenants)
	}
	if s.isKnownTenant(t.Context(), hashiraTenant) {
		t.Fatal("a tenant outside DEV_ISSUER_TENANTS is unknown without Hashira")
	}
}

func requestTenantToken(t *testing.T, serverURL, tenantID string) (*http.Response, string) {
	t.Helper()
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {"e2e"}, "scope": {"ledger:ledgers:read"}, "tenant_id": {tenantID}}
	resp, err := http.PostForm(serverURL+tokenPath, form)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return resp, body.AccessToken
}

func TestTokenEndpointLooksUpATenantHashiraJustCreated(t *testing.T) {
	hashira := startFakeHashira(t)
	hashira.healthy.Store(true)
	_, key, issuer := startIssuerWithHashira(t, hashira)

	resp, accessToken := requestTenantToken(t, issuer.URL, hashiraTenant)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	token, err := jwt.ParseSigned(accessToken, []jose.SignatureAlgorithm{jose.EdDSA})
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		TID string `json:"tid"`
	}
	if err := token.Claims(key.private.Public(), &claims); err != nil {
		t.Fatal(err)
	}
	if claims.TID != hashiraTenant || token.Headers[0].KeyID != hashiraTenant+"-v1" {
		t.Fatalf("tid = %q kid = %q", claims.TID, token.Headers[0].KeyID)
	}
	if ids := fetchKeyIDs(t, issuer.URL); !slices.Contains(ids, hashiraTenant+"-v1") {
		t.Fatalf("JWKS after the token = %v", ids)
	}

	if resp, _ := requestTenantToken(t, issuer.URL, "01990000-0000-7000-8000-0000000000ee"); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown tenant: status = %d", resp.StatusCode)
	}
}
