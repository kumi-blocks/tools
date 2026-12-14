package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

func TestMintedTokenVerifiesAgainstServedJWKS(t *testing.T) {
	s := settings{seed: defaultSeed, issuer: defaultIssuer, audience: defaultAudience, tenants: listTenants(defaultTenants, defaultPlatform)}
	key := deriveKey(s.seed)
	server := httptest.NewServer(newHandler(s, key))
	defer server.Close()
	resp, err := http.Get(server.URL + jwksPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var jwks jose.JSONWebKeySet
	if err = json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err = mint(s, []string{"--tid", "01990000-0000-7000-8000-00000000000a", "--scope", "a:read,a:write", "--scope", "b:read"}, &out); err != nil {
		t.Fatal(err)
	}
	token, err := jwt.ParseSigned(strings.TrimSpace(out.String()), []jose.SignatureAlgorithm{jose.EdDSA})
	if err != nil {
		t.Fatal(err)
	}
	if token.Headers[0].KeyID != "01990000-0000-7000-8000-00000000000a-v1" {
		t.Fatalf("kid = %q, want the tenant's", token.Headers[0].KeyID)
	}
	keys := jwks.Key(token.Headers[0].KeyID)
	if len(keys) != 1 {
		t.Fatalf("kid %q not served", token.Headers[0].KeyID)
	}
	var claims struct {
		jwt.Claims
		TID   string `json:"tid"`
		Scope string `json:"scope"`
	}
	if err := token.Claims(keys[0].Key, &claims); err != nil {
		t.Fatal(err)
	}
	if err := claims.Validate(jwt.Expected{Issuer: defaultIssuer, AnyAudience: jwt.Audience{defaultAudience}, Time: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if claims.TID != "01990000-0000-7000-8000-00000000000a" || claims.Scope != "a:read a:write b:read" {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestMintNeedsTenant(t *testing.T) {
	if err := mint(settings{seed: defaultSeed}, nil, &bytes.Buffer{}); err == nil {
		t.Fatal("want error without --tid")
	}
}

func TestDerivedKeyIsStable(t *testing.T) {
	a, b, c := deriveKey("x"), deriveKey("x"), deriveKey("y")
	if !a.private.Equal(b.private) || a.private.Equal(c.private) {
		t.Fatal("key must depend only on the seed")
	}
}

func TestJWKSPublishesTheKidOfEachTenant(t *testing.T) {
	tenants := listTenants(" 01990000-0000-7000-8000-00000000000a, ,"+defaultPlatform, defaultPlatform)
	if len(tenants) != 2 || tenants[0] != defaultPlatform {
		t.Fatalf("tenants = %v", tenants)
	}
	jwks := deriveKey("x").toJWKS(tenants)
	if len(jwks.Key(defaultPlatform+"-v1")) != 1 || len(jwks.Key("01990000-0000-7000-8000-00000000000a-v1")) != 1 {
		t.Fatalf("jwks = %+v", jwks)
	}
}

func TestTokenEndpointIssuesPlatformMachineTokens(t *testing.T) {
	s := settings{seed: defaultSeed, issuer: defaultIssuer, audience: defaultAudience, platformTenant: defaultPlatform}
	key := deriveKey(s.seed)
	server := httptest.NewServer(newHandler(s, key))
	defer server.Close()

	form := url.Values{"grant_type": {"client_credentials"}, "scope": {"hashira:placement:read"}, "audience": {"hashira"}}
	req, err := http.NewRequest(http.MethodPost, server.URL+tokenPath, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth("core-kura", "dev")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.TokenType != "Bearer" || body.ExpiresIn != 3600 {
		t.Fatalf("status = %d body = %+v err = %v", resp.StatusCode, body, err)
	}
	token, err := jwt.ParseSigned(body.AccessToken, []jose.SignatureAlgorithm{jose.EdDSA})
	if err != nil {
		t.Fatal(err)
	}
	var claims struct {
		jwt.Claims
		TID      string `json:"tid"`
		Scope    string `json:"scope"`
		ClientID string `json:"client_id"`
	}
	if err := token.Claims(key.private.Public(), &claims); err != nil {
		t.Fatal(err)
	}
	if token.Headers[0].KeyID != defaultPlatform+"-v1" {
		t.Fatalf("kid = %q", token.Headers[0].KeyID)
	}
	if claims.TID != defaultPlatform || claims.Scope != "hashira:placement:read" || claims.ClientID != "core-kura" || !claims.Audience.Contains("hashira") {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestTokenEndpointRejectsOtherGrants(t *testing.T) {
	s := settings{seed: defaultSeed, issuer: defaultIssuer, audience: defaultAudience, platformTenant: defaultPlatform}
	key := deriveKey(s.seed)
	server := httptest.NewServer(newHandler(s, key))
	defer server.Close()
	for _, form := range []url.Values{{"grant_type": {"password"}}, {"grant_type": {"client_credentials"}}} {
		resp, err := http.PostForm(server.URL+tokenPath, form)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("form %v: status = %d", form, resp.StatusCode)
		}
	}
}
