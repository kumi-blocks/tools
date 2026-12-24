.PHONY: test lint vuln secrets pre-push check-tools

GO_TOOLS := contract-gate dev-issuer kumi-license
ACTIONLINT_VERSION := v1.7.12

test:
	$(MAKE) -C kumi-apitools test
	scripts/release/test.sh
	$(MAKE) -C kumi-apitools -f mk/api.mk APITOOLS_DIR=. APITOOLS_VERSION=$$(cat kumi-apitools/VERSION) $(CURDIR)/kumi-apitools/.bin/vacuum $(CURDIR)/kumi-apitools/.bin/oasdiff
	VACUUM=$(CURDIR)/kumi-apitools/.bin/vacuum OASDIFF=$(CURDIR)/kumi-apitools/.bin/oasdiff VACUUM_RULESET=$(CURDIR)/kumi-apitools/config/vacuum.yaml scripts/openapi/test.sh
	@set -e; for t in $(GO_TOOLS); do echo "== test $$t"; (cd $$t && GOWORK=off go test -race -count=1 -cover ./...); done

lint:
	$(MAKE) -C kumi-apitools lint
	shellcheck scripts/*.sh scripts/release/*.sh scripts/openapi/*.sh
	GOWORK=off go run github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION) -ignore 'property "target" is not defined in object type \{\}'
	scripts/check-workflow-refs.sh
	@set -e; for t in $(GO_TOOLS); do echo "== lint $$t"; (cd $$t && test -z "$$(gofmt -l .)" && GOWORK=off go vet ./...); done

# vuln fails when the code reaches a published vulnerability, and not when go.mod only names it. Where vuln.go.dev is
# blocked, VULN_DB is the address of a copy (file://...).
GOVULNCHECK_VERSION := v1.11.0
VULN_DB ?= https://vuln.go.dev
vuln:
	@set -e; for t in kumi-apitools $(GO_TOOLS); do echo "== vuln $$t"; (cd $$t && GOWORK=off go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) -db $(VULN_DB) ./...); done

# secrets looks for a secret in the commits that are not in develop yet: after the push it is public.
GITLEAKS_VERSION := v8.30.1
secrets:
	GOWORK=off go run github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION) git --no-banner --redact --log-opts origin/develop..HEAD .

# pre-push is the gate of develop: what the CI runs, plus vuln and secrets, which the CI does not run.
pre-push: check-tools lint vuln secrets test

# Another linter version passes here and fails in the CI, and the yq of some Linux packages is another program.
GOLANGCI_LINT_VERSION := $(patsubst v%,%,$(shell sed -n 's/^  GOLANGCI_LINT_VERSION: //p' .github/workflows/go-ci.yml))
check-tools:
	@v="$$(golangci-lint version --short)"; test "$$v" = "$(GOLANGCI_LINT_VERSION)" || { echo "golangci-lint is $$v and the CI uses $(GOLANGCI_LINT_VERSION): go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$(GOLANGCI_LINT_VERSION)"; exit 1; }
	@yq --version 2>&1 | grep -q mikefarah || { echo "yq must be the one of mikefarah, v4: go install github.com/mikefarah/yq/v4@latest"; exit 1; }
	@command -v shellcheck >/dev/null || { echo "shellcheck is missing"; exit 1; }
