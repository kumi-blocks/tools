.PHONY: test lint java-test java-format

GO_TOOLS := dev-issuer smoke chaos/outbox-crash

test:
	$(MAKE) -C kumi-apitools test
	@set -e; for t in $(GO_TOOLS); do echo "== test $$t"; (cd $$t && GOWORK=off go test -race -count=1 -cover ./...); done

lint:
	$(MAKE) -C kumi-apitools lint
	@set -e; for t in $(GO_TOOLS); do echo "== lint $$t"; (cd $$t && test -z "$$(gofmt -l .)" && GOWORK=off go vet ./...); done

java-test:
	$(MAKE) -C java-service-template java-test

java-format:
	$(MAKE) -C java-service-template java-format
