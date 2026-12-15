//go:build e2e

package e2e

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	kagiTenantsScope = "kagi:tenants:write"
	kagiAppPrefix    = "e2e-"
	kagiLedgerRole   = "e2e-ledger"
	kagiStaleAfter   = time.Hour
	kagiPageLimit    = "200"
)

var (
	kagiAdminScopes  = []string{"kagi:roles:read", "kagi:roles:write", "kagi:apps:read", "kagi:apps:write"}
	kagiLedgerScopes = []string{ledgerRead, ledgerWrite, "ledger:assets:read"}
)

type clientCredentials struct {
	id     string
	secret string
}

type kagiApp struct {
	id          string
	credentials clientCredentials
}

type kagiTenant struct {
	admin  kagiApp
	ledger kagiApp
}

// kagi issues tokens from Kagi apps (ADR-0021). Per tenant, once per run, it asks the platform for an admin app,
// ensures the e2e-ledger role and creates the run's ledger app; release deletes both.
type kagi struct {
	baseURL  string
	client   *http.Client
	platform clientCredentials
	run      string

	mu      sync.Mutex
	tenants map[string]*kagiTenant
}

func newKagi(baseURL string, client *http.Client, platform clientCredentials) *kagi {
	return &kagi{baseURL: baseURL, client: client, platform: platform, run: newRandomHex(6), tenants: map[string]*kagiTenant{}}
}

// issuePlatformToken ignores the audience: Kagi sets aud from the blocks of the granted scopes.
func (k *kagi) issuePlatformToken(ctx context.Context, _ string, scopes ...string) (string, error) {
	return k.requestToken(ctx, k.platform, scopes)
}

func (k *kagi) issueTenantToken(ctx context.Context, tenantID string, scopes ...string) (string, error) {
	t, err := k.prepareTenant(ctx, tenantID)
	if err != nil {
		return "", err
	}
	return k.requestToken(ctx, t.ledger.credentials, scopes)
}

func (k *kagi) prepareTenant(ctx context.Context, tenantID string) (*kagiTenant, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if t, ok := k.tenants[tenantID]; ok && t.ledger.id != "" {
		return t, nil
	}
	t := k.tenants[tenantID]
	if t == nil {
		platformToken, err := k.requestToken(ctx, k.platform, []string{kagiTenantsScope})
		if err != nil {
			return nil, err
		}
		admin, err := k.createAdminApp(ctx, platformToken, tenantID)
		if err != nil {
			return nil, err
		}
		t = &kagiTenant{admin: admin}
		k.tenants[tenantID] = t
	}
	adminToken, err := k.requestToken(ctx, t.admin.credentials, kagiAdminScopes)
	if err != nil {
		return nil, err
	}
	if err := k.deleteStaleApps(ctx, adminToken, t.admin.id); err != nil {
		return nil, fmt.Errorf("tenant %s: %w", tenantID, err)
	}
	roleID, err := k.ensureLedgerRole(ctx, adminToken)
	if err != nil {
		return nil, fmt.Errorf("tenant %s: %w", tenantID, err)
	}
	if t.ledger, err = k.createApp(ctx, adminToken, kagiAppPrefix+k.run, roleID); err != nil {
		return nil, fmt.Errorf("tenant %s: %w", tenantID, err)
	}
	return t, nil
}

// release deletes the apps of this run: the ledger apps, then the admin apps that deleted them.
func (k *kagi) release(ctx context.Context) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	var errs []error
	for tenantID, t := range k.tenants {
		adminToken, err := k.requestToken(ctx, t.admin.credentials, kagiAdminScopes)
		if err != nil {
			errs = append(errs, fmt.Errorf("tenant %s: %w", tenantID, err))
			continue
		}
		for _, app := range []kagiApp{t.ledger, t.admin} {
			if app.id == "" {
				continue
			}
			if err := k.deleteApp(ctx, adminToken, app.id); err != nil {
				errs = append(errs, fmt.Errorf("tenant %s: %w", tenantID, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (k *kagi) requestToken(ctx context.Context, c clientCredentials, scopes []string) (string, error) {
	form := url.Values{"grant_type": {"client_credentials"}, "scope": {strings.Join(scopes, " ")}}
	auth := url.QueryEscape(c.id) + ":" + url.QueryEscape(c.secret)
	resp, err := doRequest(ctx, k.client, request{
		method:  http.MethodPost,
		url:     k.baseURL + "/oauth2/token",
		form:    form,
		headers: map[string]string{"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(auth))},
	})
	if err != nil {
		return "", err
	}
	if resp.status != http.StatusOK {
		return "", fmt.Errorf("kagi token for %s: %s", c.id, resp.describe())
	}
	body, err := decodeJSON[struct {
		AccessToken string `json:"access_token"`
	}](resp)
	return body.AccessToken, err
}

type kagiAppBody struct {
	AppID        string    `json:"app_id"`
	Name         string    `json:"name"`
	ClientID     string    `json:"client_id"`
	ClientSecret string    `json:"client_secret"`
	CreatedAt    time.Time `json:"created_at"`
}

func (b kagiAppBody) toApp() kagiApp {
	return kagiApp{id: b.AppID, credentials: clientCredentials{id: b.ClientID, secret: b.ClientSecret}}
}

type kagiRoleBody struct {
	RoleID string   `json:"role_id"`
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

func (k *kagi) call(ctx context.Context, method, path, token string, body any) (response, error) {
	return doRequest(ctx, k.client, request{method: method, url: k.baseURL + path, token: token, body: body})
}

func (k *kagi) createAdminApp(ctx context.Context, platformToken, tenantID string) (kagiApp, error) {
	resp, err := k.call(ctx, http.MethodPost, "/v1/tenants/"+tenantID+"/admin-apps", platformToken, map[string]string{"name": kagiAppPrefix + "admin-" + k.run})
	if err != nil {
		return kagiApp{}, err
	}
	if resp.status != http.StatusCreated {
		return kagiApp{}, fmt.Errorf("create admin app in tenant %s: %s", tenantID, resp.describe())
	}
	body, err := decodeJSON[kagiAppBody](resp)
	return body.toApp(), err
}

func (k *kagi) createApp(ctx context.Context, adminToken, name, roleID string) (kagiApp, error) {
	resp, err := k.call(ctx, http.MethodPost, "/v1/apps", adminToken, map[string]any{"name": name, "role_ids": []string{roleID}})
	if err != nil {
		return kagiApp{}, err
	}
	if resp.status != http.StatusCreated {
		return kagiApp{}, fmt.Errorf("create app %s: %s", name, resp.describe())
	}
	body, err := decodeJSON[kagiAppBody](resp)
	return body.toApp(), err
}

func (k *kagi) deleteApp(ctx context.Context, adminToken, appID string) error {
	resp, err := k.call(ctx, http.MethodDelete, "/v1/apps/"+appID, adminToken, nil)
	if err != nil {
		return err
	}
	if resp.status != http.StatusNoContent && resp.status != http.StatusOK && resp.status != http.StatusNotFound {
		return fmt.Errorf("delete app %s: %s", appID, resp.describe())
	}
	return nil
}

// deleteStaleApps deletes e2e apps older than kagiStaleAfter: a run that died before release left them.
func (k *kagi) deleteStaleApps(ctx context.Context, adminToken, keepID string) error {
	apps, err := listKagiPages[kagiAppBody](ctx, k, "/v1/apps", adminToken)
	if err != nil {
		return err
	}
	cutoff := time.Now().Add(-kagiStaleAfter)
	for _, a := range apps {
		if a.AppID == keepID || !strings.HasPrefix(a.Name, kagiAppPrefix) || !a.CreatedAt.Before(cutoff) {
			continue
		}
		if err := k.deleteApp(ctx, adminToken, a.AppID); err != nil {
			return err
		}
		fmt.Printf("deleted stale kagi app %s (%s, created %s)\n", a.Name, a.AppID, a.CreatedAt.Format(time.RFC3339))
	}
	return nil
}

// ensureLedgerRole creates the e2e-ledger role or reuses the one a previous run created, fixing its scopes.
func (k *kagi) ensureLedgerRole(ctx context.Context, adminToken string) (string, error) {
	resp, err := k.call(ctx, http.MethodPost, "/v1/roles", adminToken, map[string]any{"name": kagiLedgerRole, "description": "e2e ledger app", "scopes": kagiLedgerScopes})
	if err != nil {
		return "", err
	}
	switch resp.status {
	case http.StatusCreated:
		role, err := decodeJSON[kagiRoleBody](resp)
		return role.RoleID, err
	case http.StatusConflict:
		return k.reuseLedgerRole(ctx, adminToken)
	default:
		return "", fmt.Errorf("create role %s: %s", kagiLedgerRole, resp.describe())
	}
}

func (k *kagi) reuseLedgerRole(ctx context.Context, adminToken string) (string, error) {
	roles, err := listKagiPages[kagiRoleBody](ctx, k, "/v1/roles", adminToken)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(roles, func(r kagiRoleBody) bool { return r.Name == kagiLedgerRole })
	if i < 0 {
		return "", fmt.Errorf("role %s conflicts but is not listed", kagiLedgerRole)
	}
	role := roles[i]
	if hasSameScopes(role.Scopes, kagiLedgerScopes) {
		return role.RoleID, nil
	}
	resp, err := k.call(ctx, http.MethodPut, "/v1/roles/"+role.RoleID, adminToken, map[string]any{"scopes": kagiLedgerScopes})
	if err != nil {
		return "", err
	}
	if resp.status != http.StatusOK {
		return "", fmt.Errorf("update role %s: %s", kagiLedgerRole, resp.describe())
	}
	return role.RoleID, nil
}

func hasSameScopes(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func listKagiPages[T any](ctx context.Context, k *kagi, path, token string) ([]T, error) {
	var items []T
	cursor := ""
	for {
		query := url.Values{"limit": {kagiPageLimit}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		resp, err := k.call(ctx, http.MethodGet, path+"?"+query.Encode(), token, nil)
		if err != nil {
			return nil, err
		}
		if resp.status != http.StatusOK {
			return nil, fmt.Errorf("list %s: %s", path, resp.describe())
		}
		page, err := decodeJSON[struct {
			Data []T `json:"data"`
			Page struct {
				HasMore    bool   `json:"has_more"`
				NextCursor string `json:"next_cursor"`
			} `json:"page"`
		}](resp)
		if err != nil {
			return nil, err
		}
		items = append(items, page.Data...)
		if !page.Page.HasMore || page.Page.NextCursor == "" {
			return items, nil
		}
		cursor = page.Page.NextCursor
	}
}
