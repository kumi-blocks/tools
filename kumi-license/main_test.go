package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kumi-blocks/libs/kumi-core/go/clock"
	"github.com/kumi-blocks/libs/kumi-core/go/errs"
	"github.com/kumi-blocks/libs/kumi-core/go/ids"
	"github.com/kumi-blocks/libs/kumi-license/go/license"
	"github.com/kumi-blocks/libs/kumi-tenancy/go/registry"
	"github.com/kumi-blocks/libs/kumi-tenancy/go/tenancy"
)

const tenantID = "019400d2-5c1e-7a00-8000-000000000001"

var (
	issuedAt  = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	notBefore = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	expiresAt = time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)
)

type harness struct {
	env  map[string]string
	key  string
	logs *bytes.Buffer
}

func newHarness(key string) *harness {
	return &harness{env: map[string]string{}, key: key, logs: &bytes.Buffer{}}
}

func (h *harness) run(args ...string) (string, error) {
	out := &bytes.Buffer{}
	c := command{
		lookup: func(name string) (string, bool) {
			v, ok := h.env[name]
			return v, ok
		},
		stdin:  strings.NewReader(h.key),
		out:    out,
		logger: slog.New(slog.NewJSONHandler(h.logs, nil)),
		now:    func() time.Time { return issuedAt },
	}
	err := c.run(context.Background(), args)
	return out.String(), err
}

func (h *harness) mustRun(t *testing.T, args ...string) string {
	t.Helper()
	out, err := h.run(args...)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out
}

func buildPEMKey(t *testing.T, pkcs8 bool) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	blockType, marshal := "EC PRIVATE KEY", func() ([]byte, error) { return x509.MarshalECPrivateKey(key) }
	if pkcs8 {
		blockType, marshal = "PRIVATE KEY", func() ([]byte, error) { return x509.MarshalPKCS8PrivateKey(key) }
	}
	der, err := marshal()
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der}))
}

func writeTrustedKeys(t *testing.T, entries ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "trusted_keys.json")
	body := `{"keys":[` + strings.Join(entries, ",") + `]}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func (h *harness) trustOwnKey(t *testing.T) string {
	t.Helper()
	return writeTrustedKeys(t, strings.TrimSpace(h.mustRun(t, "public-key", "-key-stdin")))
}

func (h *harness) issueBYOC(t *testing.T, expiry time.Time) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "acme-prod")
	h.mustRun(t, "issue-byoc", "-key-stdin", "-customer", "acme", "-deployment-id", "acme-prod", "-tenant-id", tenantID,
		"-products", "kura, nagare", "-not-before", notBefore.Format(time.RFC3339), "-expires-at", expiry.Format(time.RFC3339), "-out-dir", dir)
	return dir
}

func startChecker(t *testing.T, trustedPath, licensePath string, now time.Time) (*license.Checker, error) {
	t.Helper()
	raw, err := os.ReadFile(trustedPath)
	if err != nil {
		t.Fatal(err)
	}
	trusted, err := license.ParseTrustedKeys(raw)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := license.NewVerifier(trusted)
	if err != nil {
		t.Fatal(err)
	}
	cfg := license.Config{File: licensePath, Product: "nagare", DeploymentID: "acme-prod", CheckEvery: time.Hour}
	return license.NewChecker(cfg, verifier, slog.New(slog.DiscardHandler), license.WithClock(clock.NewFake(now)))
}

func TestBYOCPackageIsAcceptedByTheProducts(t *testing.T) {
	for _, pkcs8 := range []bool{false, true} {
		h := newHarness(buildPEMKey(t, pkcs8))
		trusted := h.trustOwnKey(t)

		dir := h.issueBYOC(t, expiresAt)

		checker, err := startChecker(t, trusted, filepath.Join(dir, licenseFileName), notBefore.Add(24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		status := checker.ReadStatus()
		if status.State != license.StateActive || status.License.Customer != "acme" || !status.License.Covers("kura") {
			t.Fatalf("status = %+v", status)
		}
		if activeErr := checker.RequireActive(context.Background()); activeErr != nil {
			t.Fatal(activeErr)
		}

		reg := registry.New()
		if _, feedErr := registry.NewFileFeed(registry.FileConfig{Path: filepath.Join(dir, tenantsFileName)}, reg); feedErr != nil {
			t.Fatal(feedErr)
		}
		id, err := ids.Parse(tenantID)
		if err != nil {
			t.Fatal(err)
		}
		rec, ok := reg.Lookup(id)
		if !ok || rec.Status != tenancy.StatusActive || len(rec.Products) != 2 || rec.Version != issuedAt.Unix() {
			t.Fatalf("record = %+v, found %v", rec, ok)
		}
		if _, ok := rec.Products["nagare"]; !ok {
			t.Fatalf("products = %v", rec.Products)
		}
	}
}

func TestIssueBYOCPrintsTheSummaryAndLogsNoKey(t *testing.T) {
	h := newHarness(buildPEMKey(t, true))
	dir := filepath.Join(t.TempDir(), "pkg")

	out := h.mustRun(t, "issue-byoc", "-key-stdin", "-customer", "acme", "-deployment-id", "acme-prod", "-tenant-id", tenantID,
		"-products", "kura", "-expires-at", expiresAt.Format(time.RFC3339), "-out-dir", dir)

	var summary byocSummary
	if err := json.Unmarshal([]byte(out), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.TenantID != tenantID || summary.KeyID == "" || len(summary.Files) != 2 || !summary.NotBefore.Equal(issuedAt) {
		t.Fatalf("summary = %+v", summary)
	}
	for _, name := range []string{licenseFileName, tenantsFileName} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %v", name, info.Mode().Perm())
		}
	}
	if strings.Contains(h.logs.String(), "PRIVATE KEY") || !strings.Contains(h.logs.String(), "byoc package issued") {
		t.Fatalf("logs = %q", h.logs)
	}
	if _, err := h.run("issue-byoc", "-key-stdin", "-customer", "acme", "-deployment-id", "acme-prod", "-tenant-id", tenantID,
		"-products", "kura", "-expires-at", expiresAt.Format(time.RFC3339), "-out-dir", dir); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second issue into the same dir: %v", err)
	}
}

func TestTamperedLicenseIsRefused(t *testing.T) {
	h := newHarness(buildPEMKey(t, false))
	trusted := h.trustOwnKey(t)
	file := filepath.Join(h.issueBYOC(t, expiresAt), licenseFileName)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(strings.TrimSpace(string(raw)), ".")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	forged := bytes.Replace(payload, []byte(`"products":["kura","nagare"]`), []byte(`"products":["kura","nagare","kanri"]`), 1)
	if bytes.Equal(forged, payload) {
		t.Fatalf("payload = %s", payload)
	}
	tampered := filepath.Join(t.TempDir(), licenseFileName)
	body := parts[0] + "." + base64.RawURLEncoding.EncodeToString(forged) + "." + parts[2] + "\n"
	if err := os.WriteFile(tampered, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	_, startErr := startChecker(t, trusted, tampered, notBefore.Add(time.Hour))
	_, verifyErr := h.run("verify", "-file", tampered, "-trusted-keys", trusted)

	for _, err := range []error{startErr, verifyErr} {
		if !errors.Is(err, license.ErrInvalid) || !strings.Contains(err.Error(), "signature does not match") {
			t.Fatalf("err = %v", err)
		}
	}
}

func TestLicenseFromAnUntrustedKeyIsRefused(t *testing.T) {
	h := newHarness(buildPEMKey(t, true))
	other := newHarness(buildPEMKey(t, true))
	file := filepath.Join(h.issueBYOC(t, expiresAt), licenseFileName)

	_, startErr := startChecker(t, other.trustOwnKey(t), file, notBefore.Add(time.Hour))
	_, verifyErr := h.run("verify", "-file", file, "-trusted-keys", other.trustOwnKey(t))

	for _, err := range []error{startErr, verifyErr} {
		if !errors.Is(err, license.ErrInvalid) || !strings.Contains(err.Error(), "unknown key") {
			t.Fatalf("err = %v", err)
		}
	}
}

func TestReleaseKeysRefuseALicenseFromAnotherKey(t *testing.T) {
	h := newHarness(buildPEMKey(t, true))
	file := filepath.Join(h.issueBYOC(t, expiresAt), licenseFileName)

	_, err := h.run("verify", "-file", file, "-at", notBefore.Add(time.Hour).Format(time.RFC3339))
	if !errors.Is(err, license.ErrInvalid) || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("err = %v", err)
	}
}

func TestExpiredLicenseBlocksAdminAndFailsVerify(t *testing.T) {
	h := newHarness(buildPEMKey(t, false))
	trusted := h.trustOwnKey(t)
	file := filepath.Join(h.issueBYOC(t, expiresAt), licenseFileName)

	checker, err := startChecker(t, trusted, file, expiresAt.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !errs.HasCode(checker.RequireActive(context.Background()), errs.LicenseExpired) {
		t.Fatalf("state = %+v", checker.ReadStatus())
	}

	_, err = h.run("verify", "-file", file, "-trusted-keys", trusted, "-at", expiresAt.Format(time.RFC3339))
	if err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("verify expired: %v", err)
	}
	_, err = h.run("verify", "-file", file, "-trusted-keys", trusted, "-at", notBefore.Add(-time.Second).Format(time.RFC3339))
	if err == nil || !strings.Contains(err.Error(), "not valid before") {
		t.Fatalf("verify early: %v", err)
	}
	out := h.mustRun(t, "verify", "-file", file, "-trusted-keys", trusted, "-at", notBefore.Format(time.RFC3339))
	var l license.License
	if err := json.Unmarshal([]byte(out), &l); err != nil || l.DeploymentID != "acme-prod" {
		t.Fatalf("verify = %s, %v", out, err)
	}
}

func TestIssueWritesOnlyTheLicense(t *testing.T) {
	h := newHarness(buildPEMKey(t, false))
	trusted := h.trustOwnKey(t)
	file := filepath.Join(t.TempDir(), licenseFileName)

	stdout := h.mustRun(t, "issue", "-key-stdin", "-customer", "acme", "-deployment-id", "acme-saas", "-products", "kura",
		"-plugins", "pix", "-expires-at", expiresAt.Format(time.RFC3339))
	h.mustRun(t, "issue", "-key-stdin", "-customer", "acme", "-deployment-id", "acme-saas", "-products", "kura",
		"-expires-at", expiresAt.Format(time.RFC3339), "-out", file)

	if strings.Count(stdout, ".") != 2 {
		t.Fatalf("stdout = %q", stdout)
	}
	if _, err := h.run("verify", "-file", file, "-trusted-keys", trusted); err != nil {
		t.Fatal(err)
	}
}

func writeRingVersion(t *testing.T, dir, name string, modified time.Time) {
	t.Helper()
	path := filepath.Join(dir, "kumi-license", name)
	if err := os.WriteFile(path, []byte(buildPEMKey(t, true)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
}

func readKeyID(t *testing.T, entry string) string {
	t.Helper()
	var k struct {
		KID string `json:"kid"`
	}
	if err := json.Unmarshal([]byte(entry), &k); err != nil {
		t.Fatal(err)
	}
	return k.KID
}

func TestKidPicksTheRingVersionToSignWith(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "kumi-license"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeRingVersion(t, dir, "v1.pem", issuedAt.Add(-48*time.Hour))
	writeRingVersion(t, dir, "v2.pem", issuedAt.Add(-time.Hour))
	h := newHarness("")
	h.env = map[string]string{"KEYS_PROVIDER": "local", "KEYS_LOCAL_DIR": dir}

	newest := strings.TrimSpace(h.mustRun(t, "public-key"))
	versionOne, err := os.ReadFile(filepath.Join(dir, "kumi-license", "v1.pem"))
	if err != nil {
		t.Fatal(err)
	}
	oldest := strings.TrimSpace(newHarness(string(versionOne)).mustRun(t, "public-key", "-key-stdin"))
	oldKID := readKeyID(t, oldest)
	if readKeyID(t, newest) == oldKID {
		t.Fatal("the default version is not the newest one")
	}
	onlyOld := writeTrustedKeys(t, oldest)
	file := filepath.Join(t.TempDir(), licenseFileName)

	h.mustRun(t, "issue", "-kid", oldKID, "-customer", "acme", "-deployment-id", "acme-prod", "-products", "kura",
		"-expires-at", expiresAt.Format(time.RFC3339), "-out", file)

	if _, err := h.run("verify", "-file", file, "-trusted-keys", onlyOld); err != nil {
		t.Fatalf("a release that trusts only v1 refuses the license: %v", err)
	}
	if _, err := h.run("public-key", "-kid", "nope"); err == nil || !strings.Contains(err.Error(), `no key "nope"`) {
		t.Fatalf("unknown kid: %v", err)
	}
}

func TestWriteTenantsSuspendsWithoutTheKey(t *testing.T) {
	h := newHarness("")
	file := filepath.Join(t.TempDir(), tenantsFileName)

	h.mustRun(t, "write-tenants", "-tenant-id", tenantID, "-products", "kura,nagare", "-tenant-status", "suspended", "-out", file)

	records, err := registry.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Status != tenancy.StatusSuspended {
		t.Fatalf("records = %+v", records)
	}
}

func TestCommandErrors(t *testing.T) {
	key := buildPEMKey(t, false)
	licenseArgs := []string{"-customer", "acme", "-deployment-id", "d", "-products", "kura", "-expires-at", "2099-01-01T00:00:00Z"}
	byoc := slices.Concat([]string{"issue-byoc", "-key-stdin", "-out-dir", t.TempDir()}, licenseArgs)
	cases := []struct {
		name string
		env  map[string]string
		key  string
		args []string
		want string
	}{
		{"no command", nil, key, nil, "issue"},
		{"unknown command", nil, key, []string{"renew"}, "unknown command"},
		{"no key source", nil, key, []string{"public-key"}, "-key-stdin or KEYS_PROVIDER"},
		{"two key sources", map[string]string{"KEYS_PROVIDER": "vault"}, key, []string{"public-key", "-key-stdin"}, "choose one"},
		{"bad pem", nil, "nope", []string{"public-key", "-key-stdin"}, "PEM"},
		{"not a key", nil, "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n", []string{"public-key", "-key-stdin"}, "PKCS#8"},
		{"aws is gone", map[string]string{"KEYS_PROVIDER": "aws"}, key, []string{"public-key"}, `no key provider "aws"`},
		{"empty ring", map[string]string{"KEYS_PROVIDER": "local", "KEYS_LOCAL_DIR": t.TempDir()}, key, []string{"public-key"}, "kumi-license"},
		{"missing fields", nil, key, []string{"issue", "-key-stdin", "-expires-at", "2099-01-01T00:00:00Z"}, "customer"},
		{"bad expiry", nil, key, []string{"issue", "-key-stdin", "-expires-at", "tomorrow"}, "-expires-at"},
		{"bad start", nil, key, []string{"issue", "-key-stdin", "-not-before", "today"}, "-not-before"},
		{"bad flag", nil, key, []string{"issue", "-color"}, "color"},
		{"byoc without dir", nil, key, slices.Concat([]string{"issue-byoc", "-key-stdin", "-tenant-id", tenantID}, licenseArgs), "-out-dir"},
		{"byoc without tenant", nil, key, byoc, "-tenant-id is required"},
		{"byoc bad tenant", nil, key, slices.Concat(byoc, []string{"-tenant-id", "acme"}), "not a UUID"},
		{"byoc bad status", nil, key, slices.Concat(byoc, []string{"-tenant-id", tenantID, "-tenant-status", "paused"}), "unknown status"},
		{"tenants without out", nil, "", []string{"write-tenants", "-tenant-id", tenantID, "-products", "kura"}, "-out"},
		{"tenants without products", nil, "", []string{"write-tenants", "-tenant-id", tenantID, "-out", filepath.Join(t.TempDir(), "t.json")}, "-products"},
		{"bad verify time", nil, key, []string{"verify", "-file", "x", "-at", "now"}, "-at"},
		{"missing trusted file", nil, key, []string{"verify", "-file", "x", "-trusted-keys", filepath.Join(t.TempDir(), "none.json")}, "no such file"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(tc.key)
			if tc.env != nil {
				h.env = tc.env
			}
			_, err := h.run(tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if strings.Contains(h.logs.String(), "PRIVATE KEY") {
				t.Fatalf("logs = %q", h.logs)
			}
		})
	}
}
