// Package httpapi is the HTTP surface of the service, code-first with huma: the Go types and the registrations are
// the contract, and the OpenAPI document is generated from them.
package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/kumi-blocks/libs/kumi-auth/go/auth"
	"github.com/kumi-blocks/libs/kumi-core/go/errs"
	"github.com/kumi-blocks/libs/kumi-openapi/go/apierr"
	"github.com/kumi-blocks/tools/examples/service-go/internal/errcodes"
)

const (
	SecurityScheme = "bearerAuth"
	surfaceKey     = "x-kumi-surface"
	scopesKey      = "x-kumi-scopes"
)

// Scope is a scope of the service: its access rule, which kumi-auth enforces and Kagi grants by, and the words the
// console shows it with (ADR 32 and 42).
type Scope struct {
	auth.Scope `yaml:",inline"`

	Description string            `json:"description" yaml:"description"`
	Label       map[string]string `json:"label" yaml:"label"`
}

type scopeBlock struct {
	Module string  `json:"module" yaml:"module"`
	Scopes []Scope `json:"scopes" yaml:"scopes"`
}

func listScopes() scopeBlock {
	tenantCallers := []auth.Caller{auth.CallerPerson, auth.CallerApp}
	return scopeBlock{Module: "exemplo", Scopes: []Scope{
		{Scope: auth.Scope{Name: "exemplo:accounts:read", Callers: tenantCallers, Tenant: auth.ReachOwn},
			Description: "Read accounts and their balance", Label: map[string]string{"en": "Accounts", "pt": "Contas"}},
		{Scope: auth.Scope{Name: "exemplo:transfers:write", Callers: tenantCallers, Tenant: auth.ReachOwn},
			Description: "Move money between accounts", Label: map[string]string{"en": "Transfers", "pt": "Transferências"}},
	}}
}

// Accounts is what the handlers need from the domain; the example keeps it in memory.
type Accounts interface {
	FindBalance(ctx context.Context, id string) (int64, error)
	Transfer(ctx context.Context, from, to string, amount int64) error
}

type AccountOutput struct {
	Body struct {
		ID      string `json:"id" doc:"Account id"`
		Balance int64  `json:"balance" doc:"Available balance, in minor units"`
	}
}

type GetAccountInput struct {
	AccountID string `path:"account_id" doc:"Account id" minLength:"1" maxLength:"64"`
}

type CreateTransferInput struct {
	IdempotencyKey string `header:"Idempotency-Key" required:"true" minLength:"1" maxLength:"255" doc:"Unique key of the request"`
	Body           struct {
		From   string `json:"from" minLength:"1" doc:"Account debited"`
		To     string `json:"to" minLength:"1" doc:"Account credited"`
		Amount int64  `json:"amount" minimum:"1" doc:"Amount, in minor units"`
	}
}

type TransferOutput struct {
	Body struct {
		Status    string    `json:"status" enum:"posted" doc:"Always posted"`
		CreatedAt time.Time `json:"created_at" doc:"When the transfer was posted"`
	}
}

// NewConfig is the huma configuration of every Kumi service: OpenAPI 3.1, no docs, spec or schema routes of huma
// (kumi-openapi apidocs serves them, embedded), no $schema link added to bodies, the bearer scheme kumi-auth reads and
// who may call each scope, without which kumi-auth does not start.
func NewConfig() huma.Config {
	config := huma.DefaultConfig("Kumi Exemplo API", "1.0.0")
	config.Info.Description = "Example of a Kumi service written code-first with huma."
	config.Info.License = &huma.License{Name: "Proprietary", Identifier: "LicenseRef-Proprietary"}
	config.Info.Contact = &huma.Contact{Name: "Kumi", URL: "https://kumi.dev"}
	config.Servers = []*huma.Server{{URL: "https://api.kumi.dev/exemplo", Description: "Edge"}}
	config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		SecurityScheme: {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
	}
	config.Tags = []*huma.Tag{
		{Name: "Accounts", Description: "Accounts and balances."},
		{Name: "Transfers", Description: "Money between accounts."},
	}
	config.Extensions = map[string]any{scopesKey: listScopes()}
	config.DocsPath = ""
	config.OpenAPIPath = ""
	config.SchemasPath = ""
	config.CreateHooks = nil
	return config
}

// NewAPI registers every operation on mux. Each operation names its one scope in Security (kumi-auth builds the
// route policy from it), its CQRS surface and the catalog errors it can return.
func NewAPI(mux humago.Mux, accounts Accounts) huma.API {
	api := humago.New(mux, NewConfig())
	apierr.Install(api, errcodes.ListCatalog())

	huma.Register(api, apierr.Declare(huma.Operation{
		OperationID: "getAccount",
		Method:      http.MethodGet,
		Path:        "/v1/accounts/{account_id}",
		Summary:     "Get an account",
		Description: "Answers the account and its available balance.",
		Tags:        []string{"Accounts"},
		Security:    []map[string][]string{{SecurityScheme: {"exemplo:accounts:read"}}},
		Extensions:  map[string]any{surfaceKey: "query"},
	}, errcodes.AccountNotFound), func(ctx context.Context, in *GetAccountInput) (*AccountOutput, error) {
		balance, err := accounts.FindBalance(ctx, in.AccountID)
		if err != nil {
			return nil, err
		}
		out := &AccountOutput{}
		out.Body.ID = in.AccountID
		out.Body.Balance = balance
		return out, nil
	})

	huma.Register(api, apierr.Declare(huma.Operation{
		OperationID:   "createTransfer",
		Method:        http.MethodPost,
		Path:          "/v1/transfers",
		Summary:       "Create a transfer",
		Description:   "Moves amount from one account to another, atomically.",
		Tags:          []string{"Transfers"},
		DefaultStatus: http.StatusCreated,
		Security:      []map[string][]string{{SecurityScheme: {"exemplo:transfers:write"}}},
		Extensions:    map[string]any{surfaceKey: "write"},
	}, errcodes.InsufficientFunds, errcodes.AccountNotFound, errs.IdempotencyKeyRequired), func(ctx context.Context, in *CreateTransferInput) (*TransferOutput, error) {
		if err := accounts.Transfer(ctx, in.Body.From, in.Body.To, in.Body.Amount); err != nil {
			return nil, err
		}
		out := &TransferOutput{}
		out.Body.Status = "posted"
		out.Body.CreatedAt = time.Now().UTC().Truncate(time.Millisecond)
		return out, nil
	})
	return api
}

// ExportSpec is the OpenAPI document the service serves, in YAML: the routes are registered on a mux that is thrown
// away. The openapi subcommand prints it, the route policy is built from it and the docs page serves it.
func ExportSpec() ([]byte, error) {
	return NewAPI(http.NewServeMux(), nil).OpenAPI().YAML()
}
