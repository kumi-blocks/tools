.PHONY: test lint

GO_TOOLS := dev-issuer kumi-license
ACTIONLINT_VERSION := v1.7.12

test:
	$(MAKE) -C kumi-apitools test
	scripts/release/test.sh
	$(MAKE) -C kumi-apitools -f mk/api.mk APITOOLS_DIR=. APITOOLS_VERSION=$$(cat kumi-apitools/VERSION) $(CURDIR)/kumi-apitools/.bin/vacuum $(CURDIR)/kumi-apitools/.bin/oasdiff
	VACUUM=$(CURDIR)/kumi-apitools/.bin/vacuum OASDIFF=$(CURDIR)/kumi-apitools/.bin/oasdiff VACUUM_RULESET=$(CURDIR)/kumi-apitools/config/vacuum.yaml scripts/openapi/test.sh
	@set -e; for t in $(GO_TOOLS); do echo "== test $$t"; (cd $$t && GOWORK=off go test -race -count=1 -cover ./...); done

lint:
	$(MAKE) -C kumi-apitools lint
	shellcheck scripts/*.sh scripts/release/*.sh scripts/openapi/*.sh examples/api-docs/scripts/*.sh
	GOWORK=off go run github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION) -ignore 'property "target" is not defined in object type \{\}'
	scripts/check-workflow-refs.sh
	@set -e; for t in $(GO_TOOLS); do echo "== lint $$t"; (cd $$t && test -z "$$(gofmt -l .)" && GOWORK=off go vet ./...); done
