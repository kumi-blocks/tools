//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type response struct {
	status int
	header http.Header
	body   []byte
}

type problem struct {
	Code     string `json:"code"`
	Status   int    `json:"status"`
	Detail   string `json:"detail"`
	Instance string `json:"instance"`
	TraceID  string `json:"trace_id"`
}

func (r response) decodeProblem() problem {
	var p problem
	_ = json.Unmarshal(r.body, &p)
	return p
}

func (r response) describe() string {
	return fmt.Sprintf("status %d body %s", r.status, strings.TrimSpace(string(r.body)))
}

type request struct {
	method  string
	url     string
	token   string
	body    any
	headers map[string]string
	form    url.Values
}

func doRequest(ctx context.Context, client *http.Client, r request) (response, error) {
	var body io.Reader
	contentType := ""
	switch {
	case r.form != nil:
		body, contentType = strings.NewReader(r.form.Encode()), "application/x-www-form-urlencoded"
	case r.body != nil:
		raw, err := json.Marshal(r.body)
		if err != nil {
			return response{}, err
		}
		body, contentType = bytes.NewReader(raw), "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, r.method, r.url, body)
	if err != nil {
		return response{}, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	for k, v := range r.headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return response{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return response{}, err
	}
	return response{status: resp.StatusCode, header: resp.Header, body: raw}, nil
}

func decodeJSON[T any](r response) (T, error) {
	var v T
	err := json.Unmarshal(r.body, &v)
	return v, err
}

// buildEdgeClient trusts KUMI_E2E_CA_FILE when set. Without it the dev certificate (self-signed) is not verified.
func buildEdgeClient(caFile string) (*http.Client, error) {
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile == "" {
		tlsConfig.InsecureSkipVerify = true
	} else {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, err
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("no certificate in %s", caFile)
		}
		tlsConfig.RootCAs = pool
	}
	return &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{TLSClientConfig: tlsConfig, ForceAttemptHTTP2: true}}, nil
}

func newRandomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newIdempotencyKey() string { return "e2e-" + newRandomHex(16) }

type trace struct {
	id     string
	header string
}

func newTrace() trace {
	id := newRandomHex(16)
	return trace{id: id, header: "00-" + id + "-" + newRandomHex(8) + "-01"}
}

// tokenSource issues access tokens: Kagi apps (kagi_test.go) or, during the switch to Kagi, the dev-issuer still
// deployed in dev. release deletes what the source created for the run.
type tokenSource interface {
	issueTenantToken(ctx context.Context, tenantID string, scopes ...string) (string, error)
	issuePlatformToken(ctx context.Context, audience string, scopes ...string) (string, error)
	release(ctx context.Context) error
}

type devIssuer struct {
	baseURL string
	client  *http.Client
}

func (d devIssuer) issueTenantToken(ctx context.Context, tenantID string, scopes ...string) (string, error) {
	token, err := d.requestToken(ctx, url.Values{"tenant_id": {tenantID}, "audience": {"kura"}}, scopes)
	if err != nil {
		return "", err
	}
	if tid := readTenantClaim(token); tid != tenantID {
		return "", fmt.Errorf("dev-issuer issued tid %q for tenant %s: it predates tenant_id support (kumi-tools KUM-40)", tid, tenantID)
	}
	return token, nil
}

// readTenantClaim reads tid without verifying the signature: only to catch an issuer that ignored tenant_id.
func readTenantClaim(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		TID string `json:"tid"`
	}
	_ = json.Unmarshal(payload, &claims)
	return claims.TID
}

func (d devIssuer) release(context.Context) error { return nil }

func (d devIssuer) issuePlatformToken(ctx context.Context, audience string, scopes ...string) (string, error) {
	return d.requestToken(ctx, url.Values{"audience": {audience}}, scopes)
}

func (d devIssuer) requestToken(ctx context.Context, form url.Values, scopes []string) (string, error) {
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", "kumi-e2e")
	form.Set("scope", strings.Join(scopes, " "))
	resp, err := doRequest(ctx, d.client, request{method: http.MethodPost, url: d.baseURL + "/oauth2/token", form: form})
	if err != nil {
		return "", err
	}
	if resp.status != http.StatusOK {
		return "", fmt.Errorf("dev-issuer token: %s", resp.describe())
	}
	body, err := decodeJSON[struct {
		AccessToken string `json:"access_token"`
	}](resp)
	return body.AccessToken, err
}

type rateLimit struct {
	Plan              string `json:"plan"`
	RequestsPerSecond int    `json:"requests_per_second"`
	Burst             int    `json:"burst"`
}

type entitlements struct {
	Modules   []string  `json:"modules"`
	RateLimit rateLimit `json:"rate_limit"`
}

type tenant struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Status       string       `json:"status"`
	Entitlements entitlements `json:"entitlements"`
	Provisioning struct {
		Status string `json:"status"`
		Step   string `json:"step"`
		Error  string `json:"error"`
	} `json:"provisioning"`
}

type hashira struct {
	baseURL string
	client  *http.Client
	token   string
}

func (h hashira) call(ctx context.Context, method, path string, body any) (response, error) {
	r := request{method: method, url: h.baseURL + path, token: h.token, body: body}
	if method != http.MethodGet {
		r.headers = map[string]string{"Idempotency-Key": newIdempotencyKey()}
	}
	return doRequest(ctx, h.client, r)
}

func (h hashira) findTenant(ctx context.Context, name string) (tenant, bool, error) {
	cursor := ""
	for {
		path := "/v1/tenants?limit=200"
		if cursor != "" {
			path += "&cursor=" + url.QueryEscape(cursor)
		}
		resp, err := h.call(ctx, http.MethodGet, path, nil)
		if err != nil {
			return tenant{}, false, err
		}
		if resp.status != http.StatusOK {
			return tenant{}, false, fmt.Errorf("list tenants: %s", resp.describe())
		}
		page, err := decodeJSON[struct {
			Data []tenant `json:"data"`
			Page struct {
				HasMore    bool   `json:"has_more"`
				NextCursor string `json:"next_cursor"`
			} `json:"page"`
		}](resp)
		if err != nil {
			return tenant{}, false, err
		}
		for _, t := range page.Data {
			if t.Name == name {
				return t, true, nil
			}
		}
		if !page.Page.HasMore {
			return tenant{}, false, nil
		}
		cursor = page.Page.NextCursor
	}
}

func (h hashira) getTenant(ctx context.Context, id string) (tenant, error) {
	resp, err := h.call(ctx, http.MethodGet, "/v1/tenants/"+id, nil)
	if err != nil {
		return tenant{}, err
	}
	if resp.status != http.StatusOK {
		return tenant{}, fmt.Errorf("get tenant %s: %s", id, resp.describe())
	}
	return decodeJSON[tenant](resp)
}

func (h hashira) createTenant(ctx context.Context, name, slug string, ent entitlements) (tenant, error) {
	body := map[string]any{
		"name":         name,
		"mode":         "shared",
		"placements":   map[string]any{"kura": map[string]any{"cluster": "kumi-pg", "database": "kumi", "schema": "tenant_" + slug, "topic_prefix": slug}},
		"entitlements": ent,
	}
	resp, err := h.call(ctx, http.MethodPost, "/v1/tenants", body)
	if err != nil {
		return tenant{}, err
	}
	if resp.status != http.StatusCreated {
		return tenant{}, fmt.Errorf("create tenant %s: %s", name, resp.describe())
	}
	return decodeJSON[tenant](resp)
}

func (h hashira) updateEntitlements(ctx context.Context, id string, ent entitlements) error {
	resp, err := h.call(ctx, http.MethodPut, "/v1/tenants/"+id+"/entitlements", ent)
	if err != nil {
		return err
	}
	if resp.status != http.StatusOK {
		return fmt.Errorf("update entitlements %s: %s", id, resp.describe())
	}
	return nil
}

func (h hashira) updateStatus(ctx context.Context, id, status string) error {
	resp, err := h.call(ctx, http.MethodPut, "/v1/tenants/"+id+"/status", map[string]string{"status": status})
	if err != nil {
		return err
	}
	if resp.status != http.StatusOK {
		return fmt.Errorf("set status %s of %s: %s", status, id, resp.describe())
	}
	return nil
}

type tempoTrace struct {
	Trace struct {
		ResourceSpans []struct {
			Resource struct {
				Attributes []attribute `json:"attributes"`
			} `json:"resource"`
			ScopeSpans []struct {
				Spans []struct {
					Name       string      `json:"name"`
					Attributes []attribute `json:"attributes"`
				} `json:"spans"`
			} `json:"scopeSpans"`
		} `json:"resourceSpans"`
	} `json:"trace"`
}

type attribute struct {
	Key   string `json:"key"`
	Value struct {
		StringValue string `json:"stringValue"`
	} `json:"value"`
}

type span struct {
	service string
	name    string
	attrs   map[string]string
}

func (t tempoTrace) listSpans() []span {
	var spans []span
	for _, rs := range t.Trace.ResourceSpans {
		service := ""
		for _, a := range rs.Resource.Attributes {
			if a.Key == "service.name" {
				service = a.Value.StringValue
			}
		}
		for _, ss := range rs.ScopeSpans {
			for _, s := range ss.Spans {
				attrs := make(map[string]string, len(s.Attributes))
				for _, a := range s.Attributes {
					attrs[a.Key] = a.Value.StringValue
				}
				spans = append(spans, span{service: service, name: s.Name, attrs: attrs})
			}
		}
	}
	return spans
}

func fetchTrace(ctx context.Context, client *http.Client, grafanaURL, traceID string) ([]span, error) {
	resp, err := doRequest(ctx, client, request{method: http.MethodGet, url: grafanaURL + "/api/datasources/proxy/uid/tempo/api/v2/traces/" + traceID})
	if err != nil {
		return nil, err
	}
	if resp.status != http.StatusOK {
		return nil, fmt.Errorf("tempo trace %s: status %d", traceID, resp.status)
	}
	t, err := decodeJSON[tempoTrace](resp)
	return t.listSpans(), err
}
