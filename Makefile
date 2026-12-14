.PHONY: test lint e2e java-test java-format

GO_TOOLS := dev-issuer smoke chaos/outbox-crash e2e

test:
	$(MAKE) -C kumi-apitools test
	@set -e; for t in $(GO_TOOLS); do echo "== test $$t"; (cd $$t && GOWORK=off go test -race -count=1 -cover ./...); done

lint:
	$(MAKE) -C kumi-apitools lint
	@set -e; for t in $(GO_TOOLS); do echo "== lint $$t"; (cd $$t && test -z "$$(gofmt -l .)" && GOWORK=off go vet ./...); done
	cd e2e && GOWORK=off go vet -tags e2e ./...

# End-to-end against a running environment (KUMI_DEV_HOST or the KUMI_E2E_*_URL variables).
e2e:
	cd e2e && GOWORK=off go test -tags e2e -count=1 -timeout 10m -v .

java-test:
	$(MAKE) -C java-service-template java-test

java-format:
	$(MAKE) -C java-service-template java-format
