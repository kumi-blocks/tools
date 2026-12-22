package main

import (
	"archive/zip"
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

const licenseFileName = "license.jwt"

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

func buildTenantsFile(t *testing.T, version int64) []byte {
	t.Helper()
	id, err := ids.Parse(tenantID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := registry.EncodeFile([]registry.Record{{
		TenantID: id, Version: version, Status: tenancy.StatusActive,
		Products:   map[string]tenancy.Entitlement{"kura": {}},
		Extensions: map[string]registry.Extension{"kiroku": {AlwaysOn: true}, "nagare": {AlwaysOn: true}},
		UpdatedAt:  issuedAt,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func buildClaims(expiry time.Time, tenants []byte) license.License {
	l := license.License{
		ID: "0190-draft", Customer: "acme", DeploymentID: tenantID, Products: []string{"kura"},
		NotBefore: notBefore, ExpiresAt: expiry, WarnDays: 60,
	}
	if tenants != nil {
		l.RegistrySHA256 = license.HashRegistry(tenants)
	}
	return l
}

func writeFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeDraft(t *testing.T, files map[string][]byte) string {
	t.Helper()
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return writeFile(t, "draft.zip", buf.Bytes())
}

func encodeClaims(t *testing.T, l license.License) []byte {
	t.Helper()
	raw, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (h *harness) signDraft(t *testing.T, expiry time.Time) (licensePath, tenantsPath string) {
	t.Helper()
	tenants := buildTenantsFile(t, 7)
	draft := writeDraft(t, map[string][]byte{claimsFileName: encodeClaims(t, buildClaims(expiry, tenants)), tenantsFileName: tenants})
	licensePath = filepath.Join(t.TempDir(), licenseFileName)
	h.mustRun(t, "sign", "-draft", draft, "-out", licensePath, "-key-stdin")
	return licensePath, writeFile(t, tenantsFileName, tenants)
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
	cfg := license.Config{File: licensePath, Product: "kura", CheckEvery: time.Hour}
	return license.NewChecker(cfg, verifier, slog.New(slog.DiscardHandler), license.WithClock(clock.NewFake(now)))
}

func TestTheSignedDraftIsAcceptedByTheProducts(t *testing.T) {
	for _, pkcs8 := range []bool{false, true} {
		h := newHarness(buildPEMKey(t, pkcs8))
		trusted := h.trustOwnKey(t)

		licensePath, tenantsPath := h.signDraft(t, expiresAt)

		h.mustRun(t, "verify", "-file", licensePath, "-tenants-file", tenantsPath, "-trusted-keys", trusted, "-at", notBefore.Format(time.RFC3339))
		checker, err := startChecker(t, trusted, licensePath, notBefore.Add(24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if modeErr := checker.RequireRegistryMode(true); modeErr != nil {
			t.Fatal(modeErr)
		}
		reg := registry.New()
		if _, feedErr := registry.NewFileFeed(registry.FileConfig{Path: tenantsPath, Verify: checker.VerifyRegistry}, reg); feedErr != nil {
			t.Fatal(feedErr)
		}
		if tenants := reg.ListTenants(); len(tenants) != 1 || tenants[0].ID.String() != tenantID || tenants[0].Kind != tenancy.KindSaaS {
			t.Fatalf("tenants = %+v", tenants)
		}
		status := checker.ReadStatus()
		if want := buildClaims(expiresAt, buildTenantsFile(t, 7)); !bytes.Equal(encodeClaims(t, status.License), encodeClaims(t, want)) {
			t.Fatalf("license = %+v, want the claims of the draft", status.License)
		}
		info, err := os.Stat(licensePath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 || strings.Contains(h.logs.String(), "PRIVATE KEY") || !strings.Contains(h.logs.String(), "license signed") {
			t.Fatalf("mode = %v, logs = %q", info.Mode().Perm(), h.logs)
		}
	}
}

func TestSignTakesTheDraftOfOurOwnSaaSWithoutTenants(t *testing.T) {
	h := newHarness(buildPEMKey(t, true))
	trusted := h.trustOwnKey(t)
	token := h.mustRun(t, "sign", "-key-stdin", "-draft", writeDraft(t, map[string][]byte{claimsFileName: encodeClaims(t, buildClaims(expiresAt, nil))}))
	file := writeFile(t, licenseFileName, []byte(token))

	out := h.mustRun(t, "verify", "-file", file, "-trusted-keys", trusted, "-at", notBefore.Format(time.RFC3339))
	if strings.Contains(out, "registry_sha256") {
		t.Fatalf("license = %s", out)
	}
	_, err := h.run("verify", "-file", file, "-trusted-keys", trusted, "-at", notBefore.Format(time.RFC3339), "-tenants-file", writeFile(t, tenantsFileName, buildTenantsFile(t, 7)))
	if !errors.Is(err, license.ErrRegistryMismatch) {
		t.Fatalf("license without a hash with a tenants file: %v", err)
	}
}

func TestSignRefusesADraftThatDoesNotFit(t *testing.T) {
	tenants := buildTenantsFile(t, 7)
	claims := encodeClaims(t, buildClaims(expiresAt, tenants))
	notRecords := []byte("{}\n")
	unknown := bytes.Replace(claims, []byte("{"), []byte(`{"plugins":["pix"],`), 1)
	cases := map[string]struct {
		files map[string][]byte
		want  string
	}{
		"another tenants file":   {map[string][]byte{claimsFileName: claims, tenantsFileName: buildTenantsFile(t, 8)}, "not the one of the license"},
		"one more space":         {map[string][]byte{claimsFileName: claims, tenantsFileName: append(bytes.Clone(tenants), ' ')}, "not the one of the license"},
		"no tenants file":        {map[string][]byte{claimsFileName: claims}, "there is no tenants.json"},
		"no hash in the claims":  {map[string][]byte{claimsFileName: encodeClaims(t, buildClaims(expiresAt, nil)), tenantsFileName: tenants}, "no registry_sha256"},
		"tenants file unusable":  {map[string][]byte{claimsFileName: encodeClaims(t, buildClaims(expiresAt, notRecords)), tenantsFileName: notRecords}, "not a JSON array"},
		"no claims":              {map[string][]byte{tenantsFileName: tenants}, "claims.json"},
		"claim we do not know":   {map[string][]byte{claimsFileName: unknown, tenantsFileName: tenants}, "plugins"},
		"claims that end before": {map[string][]byte{claimsFileName: encodeClaims(t, buildClaims(notBefore, tenants)), tenantsFileName: tenants}, "expires_at"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(buildPEMKey(t, true))
			out, err := h.run("sign", "-key-stdin", "-draft", writeDraft(t, tc.files))
			if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" {
				t.Fatalf("out = %q, err = %v, want %q", out, err, tc.want)
			}
		})
	}
}

func TestIssueForATenantsFileAndVerifyThePair(t *testing.T) {
	h := newHarness(buildPEMKey(t, true))
	trusted := h.trustOwnKey(t)
	tenants := buildTenantsFile(t, 1)
	tenantsPath, file := writeFile(t, tenantsFileName, tenants), filepath.Join(t.TempDir(), licenseFileName)
	h.mustRun(t, "issue", "-key-stdin", "-customer", "dev", "-deployment-id", "dev", "-products", "kura", "-tenants-file", tenantsPath,
		"-expires-at", expiresAt.Format(time.RFC3339), "-out", file)

	h.mustRun(t, "verify", "-file", file, "-trusted-keys", trusted, "-tenants-file", tenantsPath)
	_, err := h.run("verify", "-file", file, "-trusted-keys", trusted, "-tenants-file", writeFile(t, tenantsFileName, bytes.TrimSpace(tenants)))
	if !errors.Is(err, license.ErrRegistryMismatch) {
		t.Fatalf("tenants file without its last newline: %v", err)
	}
	h.logs.Reset()
	out := h.mustRun(t, "verify", "-file", file, "-trusted-keys", trusted)
	if !strings.Contains(out, license.HashRegistry(tenants)) || !strings.Contains(h.logs.String(), "was not checked") {
		t.Fatalf("verify without the tenants file = %s, logs %q", out, h.logs)
	}
}

func TestTamperedLicenseIsRefused(t *testing.T) {
	h := newHarness(buildPEMKey(t, false))
	trusted := h.trustOwnKey(t)
	file, _ := h.signDraft(t, expiresAt)
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(strings.TrimSpace(string(raw)), ".")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	forged := bytes.Replace(payload, []byte(`"products":["kura"]`), []byte(`"products":["kura","kanri"]`), 1)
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
	file, _ := h.signDraft(t, expiresAt)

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
	file, _ := h.signDraft(t, expiresAt)

	_, err := h.run("verify", "-file", file, "-at", notBefore.Add(time.Hour).Format(time.RFC3339))
	if !errors.Is(err, license.ErrInvalid) || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("err = %v", err)
	}
}

func TestExpiredLicenseBlocksAdminAndFailsVerify(t *testing.T) {
	h := newHarness(buildPEMKey(t, false))
	trusted := h.trustOwnKey(t)
	file, _ := h.signDraft(t, expiresAt)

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
	if err := json.Unmarshal([]byte(out), &l); err != nil || l.DeploymentID != tenantID {
		t.Fatalf("verify = %s, %v", out, err)
	}
}

func TestIssueWritesOnlyTheLicense(t *testing.T) {
	h := newHarness(buildPEMKey(t, false))
	trusted := h.trustOwnKey(t)
	file := filepath.Join(t.TempDir(), licenseFileName)

	stdout := h.mustRun(t, "issue", "-key-stdin", "-customer", "acme", "-deployment-id", "acme-saas", "-products", "kura",
		"-expires-at", expiresAt.Format(time.RFC3339))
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

func TestCommandErrors(t *testing.T) {
	key := buildPEMKey(t, false)
	badTenants := writeFile(t, tenantsFileName, []byte("{}"))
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
		{"issue-byoc is gone", nil, key, []string{"issue-byoc", "-key-stdin"}, "unknown command"},
		{"write-tenants is gone", nil, "", []string{"write-tenants"}, "unknown command"},
		{"bad tenants file", nil, key, []string{"issue", "-key-stdin", "-tenants-file", badTenants}, "-tenants-file"},
		{"sign without a draft", nil, key, []string{"sign", "-key-stdin"}, "-draft is required"},
		{"sign what is not a zip", nil, key, []string{"sign", "-key-stdin", "-draft", badTenants}, "zip"},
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
