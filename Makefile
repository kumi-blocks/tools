.PHONY: test lint e2e kagi-token java-test java-format

GO_TOOLS := dev-issuer e2e
ACTIONLINT_VERSION := v1.7.12

test:
	$(MAKE) -C kumi-apitools test
	scripts/release/test.sh
	@set -e; for t in $(GO_TOOLS); do echo "== test $$t"; (cd $$t && GOWORK=off go test -race -count=1 -cover ./...); done

lint:
	$(MAKE) -C kumi-apitools lint
	shellcheck scripts/*.sh scripts/release/*.sh
	GOWORK=off go run github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION) -ignore 'property "target" is not defined in object type \{\}'
	scripts/check-workflow-refs.sh
	@set -e; for t in $(GO_TOOLS); do echo "== lint $$t"; (cd $$t && test -z "$$(gofmt -l .)" && GOWORK=off go vet ./...); done
	cd e2e && GOWORK=off go vet -tags e2e ./...

# End-to-end against a running environment (KUMI_DEV_HOST or the KUMI_E2E_*_URL variables).
e2e:
	cd e2e && GOWORK=off go test -tags e2e -count=1 -timeout 10m -v .

# Access token from Kagi (client credentials), for the dev cluster. KAGI_URL defaults to the compose port.
KAGI_URL ?= http://localhost:8110
CLIENT_ID ?=
CLIENT_SECRET ?=
SCOPE ?=

kagi-token:
	@test -n "$(CLIENT_ID)" -a -n "$(CLIENT_SECRET)" || { echo "set CLIENT_ID and CLIENT_SECRET" >&2; exit 1; }
	@body=$$(curl -sS --fail-with-body -u "$(CLIENT_ID):$(CLIENT_SECRET)" -d grant_type=client_credentials \
		$(if $(SCOPE),--data-urlencode "scope=$(SCOPE)") "$(KAGI_URL)/oauth2/token") || { echo "$$body" >&2; exit 1; }; \
		printf '%s\n' "$$body" | sed -n 's/.*"access_token" *: *"\([^"]*\)".*/\1/p'

java-test:
	$(MAKE) -C java-service-template java-test

java-format:
	$(MAKE) -C java-service-template java-format
