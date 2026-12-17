package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/kumi-blocks/libs/kumi-auth/go/auth"
	"github.com/kumi-blocks/libs/kumi-core/go/errs"
	"github.com/kumi-blocks/libs/kumi-openapi/go/apidocs"
	"github.com/kumi-blocks/libs/kumi-tenancy/go/tenancy"
)

const (
	DocsPublic    = "public"
	DocsProtected = "protected"
	DocsOff       = "off"
)

type RouterConfig struct {
	Verifier *auth.Verifier
	Resolver tenancy.Resolver
	Logger   *slog.Logger
	DocsMode string
	Accounts Accounts
}

// authMux puts kumi-auth in front of every route huma registers. It wraps the handler of each pattern, so the
// middleware sees r.Pattern ("GET /v1/accounts/{account_id}"), the key of the route policy.
type authMux struct {
	*http.ServeMux
	authenticate func(http.Handler) http.Handler
}

func (m authMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.Handle(pattern, m.authenticate(http.HandlerFunc(handler)))
}

// NewRouter builds the route policy from the generated document, so a scope exists only where an operation declares
// it, and serves the same document and Swagger UI under /v1/docs.
func NewRouter(cfg RouterConfig) (http.Handler, error) {
	spec, err := ExportSpec()
	if err != nil {
		return nil, fmt.Errorf("export the OpenAPI document: %w", err)
	}
	policy, err := auth.NewRoutePolicyFromOpenAPI(spec, SecurityScheme)
	if err != nil {
		return nil, err
	}
	authenticate := auth.NewMiddleware(cfg.Verifier, policy, cfg.Resolver, cfg.Logger)
	mux := http.NewServeMux()
	NewAPI(authMux{ServeMux: mux, authenticate: authenticate}, cfg.Accounts)

	if cfg.DocsMode == DocsOff {
		return mux, nil
	}
	docs, err := apidocs.NewHandler(spec, apidocs.WithTitle("Kumi Exemplo API"))
	if err != nil {
		return nil, err
	}
	var served http.Handler = docs
	if cfg.DocsMode == DocsProtected {
		served = requireToken(cfg.Verifier, docs)
	}
	if err := apidocs.Mount(mux, "/v1/docs", served); err != nil {
		return nil, err
	}
	return mux, nil
}

// requireToken asks only for a valid access token: the page has no scope in the route policy.
func requireToken(verifier *auth.Verifier, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := verifier.VerifyAuthorization(r.Context(), r.Header.Get("Authorization")); err != nil {
			kerr, ok := errs.As(err)
			if !ok {
				kerr = errs.New(errs.Unauthenticated, "")
			}
			_ = errs.WriteProblem(w, errs.ToProblem(kerr, r.URL.Path, ""))
			return
		}
		next.ServeHTTP(w, r)
	})
}
