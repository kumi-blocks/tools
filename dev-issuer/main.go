package main

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	defaultSeed     = "kumi-dev-issuer-not-a-secret"
	defaultIssuer   = "http://dev-issuer:8085"
	defaultAudience = "kura"
	defaultAddr     = ":8085"
	defaultPlatform = "01990000-0000-7000-8000-000000000001"
	defaultTenants  = "01990000-0000-7000-8000-00000000000a,01990000-0000-7000-8000-00000000000b"
	keyIDSuffix     = "-v1"
	tokenPath       = "/oauth2/token"
	machineTokenTTL = time.Hour
	jwksPath        = "/.well-known/jwks.json"
)

type signingKey struct {
	private ed25519.PrivateKey
}

type settings struct {
	seed           string
	issuer         string
	audience       string
	addr           string
	platformTenant string
	tenants        []string
	hashiraURL     string
	hashira        *hashiraTenants
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "dev-issuer:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	s := settings{
		seed:     readEnv("DEV_ISSUER_SEED", defaultSeed),
		issuer:   readEnv("DEV_ISSUER_ISSUER", defaultIssuer),
		audience: readEnv("DEV_ISSUER_AUDIENCE", defaultAudience),
		addr:     readEnv("DEV_ISSUER_ADDR", defaultAddr),

		platformTenant: readEnv("DEV_ISSUER_PLATFORM_TENANT", defaultPlatform),
		hashiraURL:     os.Getenv("DEV_ISSUER_HASHIRA_URL"),
	}
	s.tenants = listTenants(readEnv("DEV_ISSUER_TENANTS", defaultTenants), s.platformTenant)
	command := "serve"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	switch command {
	case "serve":
		return serve(s)
	case "mint":
		return mint(s, args, out)
	case "healthcheck":
		return checkHealth(s.addr)
	default:
		return fmt.Errorf("unknown command %q: use serve, mint or healthcheck", command)
	}
}

func readEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// listTenants is every tenant the JWKS publishes a kid for: the verifiers only accept a kid of the token's own tenant.
func listTenants(configured, platform string) []string {
	tenants := []string{platform}
	for _, tid := range strings.Split(configured, ",") {
		if tid = strings.TrimSpace(tid); tid != "" && !slices.Contains(tenants, tid) {
			tenants = append(tenants, tid)
		}
	}
	return tenants
}

func buildKeyID(tenantID string) string { return tenantID + keyIDSuffix }

func deriveKey(seed string) signingKey {
	sum := sha256.Sum256([]byte(seed))
	return signingKey{private: ed25519.NewKeyFromSeed(sum[:])}
}

func (k signingKey) toJWKS(tenants []string) jose.JSONWebKeySet {
	keys := make([]jose.JSONWebKey, 0, len(tenants))
	for _, tid := range tenants {
		keys = append(keys, jose.JSONWebKey{Key: k.private.Public(), KeyID: buildKeyID(tid), Algorithm: string(jose.EdDSA), Use: "sig"})
	}
	return jose.JSONWebKeySet{Keys: keys}
}

type mintRequest struct {
	tenantID string
	scopes   []string
	subject  string
	clientID string
	ttl      time.Duration
}

func (k signingKey) signToken(s settings, req mintRequest, now time.Time) (string, error) {
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.EdDSA, Key: jose.JSONWebKey{Key: k.private, KeyID: buildKeyID(req.tenantID)}},
		(&jose.SignerOptions{}).WithType("JWT"),
	)
	if err != nil {
		return "", err
	}
	claims := map[string]any{
		"iss":       s.issuer,
		"aud":       s.audience,
		"sub":       req.subject,
		"client_id": req.clientID,
		"tid":       req.tenantID,
		"scope":     strings.Join(req.scopes, " "),
		"iat":       now.Unix(),
		"nbf":       now.Unix(),
		"exp":       now.Add(req.ttl).Unix(),
	}
	return jwt.Signed(signer).Claims(claims).Serialize()
}

func mint(s settings, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("mint", flag.ContinueOnError)
	tid := fs.String("tid", "", "tenant id (tid claim), required")
	var scopes scopeList
	fs.Var(&scopes, "scope", "scope to grant; repeat or separate with spaces or commas")
	subject := fs.String("sub", "dev-user", "subject")
	clientID := fs.String("client-id", "dev-cli", "client id")
	ttl := fs.Duration("ttl", time.Hour, "token lifetime")
	fs.StringVar(&s.issuer, "iss", s.issuer, "issuer")
	fs.StringVar(&s.audience, "aud", s.audience, "audience")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *tid == "" {
		return errors.New("mint: --tid is required")
	}
	if !slices.Contains(s.tenants, *tid) {
		fmt.Fprintf(os.Stderr, "dev-issuer: %s is not in DEV_ISSUER_TENANTS, so the served JWKS has no key for this token\n", *tid)
	}
	token, err := deriveKey(s.seed).signToken(s, mintRequest{tenantID: *tid, scopes: scopes, subject: *subject, clientID: *clientID, ttl: *ttl}, time.Now())
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, token)
	return err
}

type scopeList []string

func (l *scopeList) String() string { return strings.Join(*l, " ") }

func (l *scopeList) Set(v string) error {
	*l = append(*l, strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == ',' })...)
	return nil
}

func newHandler(s settings, key signingKey) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+jwksPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, key.toJWKS(s.listKnownTenants()))
	})
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]any{
			"issuer":                                s.issuer,
			"jwks_uri":                              s.issuer + jwksPath,
			"token_endpoint":                        s.issuer + tokenPath,
			"grant_types_supported":                 []string{"client_credentials"},
			"id_token_signing_alg_values_supported": []string{string(jose.EdDSA)},
		})
	})
	mux.HandleFunc("POST "+tokenPath, func(w http.ResponseWriter, r *http.Request) {
		issueMachineToken(w, r, s, key)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

// issueMachineToken is a client credentials grant. The tid is the platform tenant, or the form's tenant_id
// when it is a tenant the JWKS publishes. Any client id and secret are accepted: dev only, like the rest of this issuer.
func issueMachineToken(w http.ResponseWriter, r *http.Request, s settings, key signingKey) {
	w.Header().Set("Cache-Control", "no-store")
	if err := r.ParseForm(); err != nil || r.PostForm.Get("grant_type") != "client_credentials" {
		writeTokenError(w, "unsupported_grant_type")
		return
	}
	clientID, _, ok := r.BasicAuth()
	if !ok {
		clientID = r.PostForm.Get("client_id")
	}
	if clientID == "" {
		writeTokenError(w, "invalid_client")
		return
	}
	audienceSettings := s
	if audience := r.PostForm.Get("audience"); audience != "" {
		audienceSettings.audience = audience
	}
	tenantID := s.platformTenant
	if requested := r.PostForm.Get("tenant_id"); requested != "" {
		if !s.isKnownTenant(r.Context(), requested) {
			writeTokenError(w, "invalid_request")
			return
		}
		tenantID = requested
	}
	req := mintRequest{tenantID: tenantID, scopes: strings.Fields(r.PostForm.Get("scope")), subject: clientID, clientID: clientID, ttl: machineTokenTTL}
	token, err := key.signToken(audienceSettings, req, time.Now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": int(machineTokenTTL.Seconds())}); err != nil {
		slog.Warn("write token response failed", "error", err)
	}
}

func writeTokenError(w http.ResponseWriter, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	if err := json.NewEncoder(w).Encode(map[string]string{"error": code}); err != nil {
		slog.Warn("write token error failed", "error", err)
	}
}

func writeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "max-age=300")
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Warn("write response failed", "error", err)
	}
}

func serve(s settings) error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	key := deriveKey(s.seed)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if s.hashiraURL != "" {
		s.hashira = newHashiraTenants(s.hashiraURL, s, key, logger)
		go s.hashira.refreshLoop(ctx, hashiraRefreshEvery)
	}
	server := &http.Server{Addr: s.addr, Handler: newHandler(s, key), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
	logger.Warn("dev issuer serving tokens signed with a public seed, never use outside local dev", "addr", s.addr, "issuer", s.issuer, "tenants", s.tenants, "hashira_url", s.hashiraURL)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func checkHealth(addr string) error {
	host := addr
	if strings.HasPrefix(host, ":") {
		host = "localhost" + host
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + host + "/healthz")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz: status %d", resp.StatusCode)
	}
	return nil
}
