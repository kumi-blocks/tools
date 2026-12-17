// Package errcodes is the error catalog of the service, written in Go: the source of the codes, of the OpenAPI
// responses (kumi-openapi apierr) and of the docs catalog. It replaces api/errors.yaml and the errgen output.
package errcodes

import "github.com/kumi-blocks/libs/kumi-core/go/errs"

var (
	InsufficientFunds = errs.Define("EXEMPLO-0001", "insufficient_funds", 422, 9, "Insufficient funds")
	AccountNotFound   = errs.Define("EXEMPLO-0002", "account_not_found", 404, 5, "Account not found")
)

// ListCatalog is every code the service can answer besides the chain ones; the contract test fails when one of them
// is not declared by any route.
func ListCatalog() []errs.Definition {
	return []errs.Definition{InsufficientFunds, AccountNotFound, errs.IdempotencyKeyRequired}
}
