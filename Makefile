.PHONY: test lint java-test java-format

GO_TOOLS := dev-issuer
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


java-test:
	$(MAKE) -C java-service-template java-test

java-format:
	$(MAKE) -C java-service-template java-format
