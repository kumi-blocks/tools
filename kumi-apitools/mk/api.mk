# kumi-apitools: contract targets shared by every repository that owns an API or an error catalog.
# The including Makefile sets APITOOLS_VERSION (the pin) and APITOOLS_DIR (a checkout of that version).

APITOOLS_FOUND := $(strip $(shell cat $(APITOOLS_DIR)/VERSION 2>/dev/null))
ifneq ($(APITOOLS_FOUND),$(APITOOLS_VERSION))
$(error kumi-apitools in $(APITOOLS_DIR) is "$(APITOOLS_FOUND)", this repository pins "$(APITOOLS_VERSION)")
endif

API_BIN := $(abspath $(APITOOLS_DIR))/.bin
API_CONFIG := $(abspath $(APITOOLS_DIR))/config
API_SCRIPTS := $(abspath $(APITOOLS_DIR))/scripts

include $(APITOOLS_DIR)/mk/versions.mk

API_DIR ?= api
API_BLOCK ?=
API_ERRORS ?= $(wildcard $(API_DIR)/errors.yaml)
API_PROTO_DIR ?= $(wildcard $(API_DIR)/proto)
API_OPENAPI_DIR ?= $(API_DIR)/openapi
API_OPENAPI ?= $(wildcard $(API_OPENAPI_DIR)/*.yaml)
API_GO_DIR ?= $(patsubst %/go.mod,%,$(wildcard $(API_DIR)/gen/go/go.mod))
API_JAVA_POM ?= $(wildcard $(API_DIR)/gen/java/pom.xml)
KUMI_CORE_VERSION ?=
KUMI_CORE_REPO ?= https://github.com/kumi-blocks/libs/kumi-core.git
KUMI_CORE_CACHE := $(HOME)/.cache/kumi/core/$(KUMI_CORE_VERSION)
API_BASE_ERRORS ?= $(if $(KUMI_CORE_VERSION),$(or $(wildcard ../../libs/kumi-core/errors.yaml),$(KUMI_CORE_CACHE)/errors.yaml))
API_ERRGEN_OUT ?= $(if $(API_GO_DIR),-go-out $(API_GO_DIR)/errcodes)
API_GENERATED ?= $(API_ERRORS) $(API_GO_DIR)
API_RELEASE_TAG ?= v*

api_empty :=
api_space := $(api_empty) $(api_empty)
api_comma := ,
api_join = $(subst $(api_space),$(api_comma),$(strip $(1)))

ERRGEN := $(API_BIN)/errgen
APIDOCS := $(API_BIN)/apidocs
VACUUM := $(API_BIN)/vacuum
OASDIFF := $(API_BIN)/oasdiff
ERRGEN_BASE := $(if $(strip $(API_BASE_ERRORS)),-base $(call api_join,$(API_BASE_ERRORS)))
ERRGEN_REFS := $(if $(strip $(API_OPENAPI)),-refs $(call api_join,$(API_OPENAPI)))
APITOOLS_SOURCES := $(shell find $(APITOOLS_DIR)/cmd $(APITOOLS_DIR)/internal -name '*.go' -not -name '*_test.go') $(APITOOLS_DIR)/go.mod

API_OS := $(shell uname -s | tr '[:upper:]' '[:lower:]')
API_ARCH := $(patsubst aarch64,arm64,$(patsubst amd64,x86_64,$(shell uname -m)))
VACUUM_PLATFORM := $(API_OS)_$(API_ARCH)
OASDIFF_PLATFORM := $(if $(filter darwin,$(API_OS)),darwin_all,$(API_OS)_$(patsubst x86_64,amd64,$(API_ARCH)))
VACUUM_SHA256 := $(VACUUM_SHA256_$(VACUUM_PLATFORM))
OASDIFF_SHA256 := $(OASDIFF_SHA256_$(OASDIFF_PLATFORM))
VACUUM_URL := https://github.com/daveshanley/vacuum/releases/download/$(VACUUM_VERSION)/vacuum_$(VACUUM_VERSION:v%=%)_$(VACUUM_PLATFORM).tar.gz
OASDIFF_URL := https://github.com/oasdiff/oasdiff/releases/download/$(OASDIFF_VERSION)/oasdiff_$(OASDIFF_VERSION:v%=%)_$(OASDIFF_PLATFORM).tar.gz

API_ENV := API_BIN=$(API_BIN) API_CONFIG=$(API_CONFIG) API_PROTO_DIR="$(API_PROTO_DIR)" API_OPENAPI="$(strip $(API_OPENAPI))" API_OPENAPI_DIR="$(API_OPENAPI_DIR)" API_JAVA_POM="$(API_JAVA_POM)" \
	API_ERRORS="$(API_ERRORS)" API_GO_DIR="$(API_GO_DIR)" API_RELEASE_TAG='$(API_RELEASE_TAG)' API_BLOCK="$(API_BLOCK)" ERRGEN=$(ERRGEN)

.PHONY: api-tools api-lint api-breaking api-generate api-generate-java api-build api-check-gen api-release

api-tools: $(API_BIN)/.installed $(VACUUM) $(OASDIFF) $(ERRGEN) $(APIDOCS)

$(API_BIN)/.installed: $(APITOOLS_DIR)/mk/versions.mk
	GOWORK=off GOBIN=$(API_BIN) go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
	GOWORK=off GOBIN=$(API_BIN) go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)
	GOWORK=off GOBIN=$(API_BIN) go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@$(OAPI_CODEGEN_VERSION)
	@touch $@

$(VACUUM): $(APITOOLS_DIR)/mk/versions.mk
ifneq ($(VACUUM_SHA256),)
	$(API_SCRIPTS)/install-release.sh $(VACUUM_URL) $(VACUUM_SHA256) vacuum $(API_BIN)
else
	GOWORK=off GOBIN=$(API_BIN) go install github.com/daveshanley/vacuum@$(VACUUM_VERSION)
endif

$(OASDIFF): $(APITOOLS_DIR)/mk/versions.mk
ifneq ($(OASDIFF_SHA256),)
	$(API_SCRIPTS)/install-release.sh $(OASDIFF_URL) $(OASDIFF_SHA256) oasdiff $(API_BIN)
else
	GOWORK=off GOBIN=$(API_BIN) go install github.com/oasdiff/oasdiff@$(OASDIFF_VERSION)
endif

$(ERRGEN): $(APITOOLS_SOURCES)
	GOWORK=off go -C $(APITOOLS_DIR) build -o $(ERRGEN) ./cmd/errgen

$(APIDOCS): $(APITOOLS_SOURCES)
	GOWORK=off go -C $(APITOOLS_DIR) build -o $(APIDOCS) ./cmd/apidocs

api-lint: api-tools $(API_BASE_ERRORS)
ifneq ($(strip $(API_PROTO_DIR)),)
	buf lint $(API_PROTO_DIR) --config $(API_CONFIG)/buf.yaml
	buf format $(API_PROTO_DIR) --diff --exit-code
endif
ifneq ($(strip $(API_OPENAPI)),)
	$(VACUUM) lint -r $(API_CONFIG)/vacuum.yaml -b -d --fail-severity warn $(API_OPENAPI)
endif
ifneq ($(strip $(API_ERRORS)),)
	$(ERRGEN) -catalog $(API_ERRORS) $(ERRGEN_BASE) $(ERRGEN_REFS)
endif

api-breaking: api-tools $(API_BASE_ERRORS)
	$(API_ENV) $(API_SCRIPTS)/breaking.sh

api-generate: api-tools $(API_BASE_ERRORS)
ifneq ($(strip $(API_ERRORS)),)
	$(ERRGEN) -catalog $(API_ERRORS) -assign $(ERRGEN_BASE) $(API_ERRGEN_OUT)
endif
ifneq ($(strip $(API_GO_DIR)),)
	$(API_ENV) $(API_SCRIPTS)/generate-go.sh
endif

api-generate-java: api-tools
ifneq ($(strip $(API_JAVA_POM)),)
	mvn -B -q -f $(API_JAVA_POM) -Dkumi.apitools.dir=$(abspath $(APITOOLS_DIR)) clean generate-sources
endif

api-build: api-tools
ifneq ($(strip $(API_GO_DIR)),)
	cd $(API_GO_DIR) && GOWORK=off go build ./... && GOWORK=off go vet ./...
endif
ifneq ($(strip $(API_JAVA_POM)),)
	mvn -B -q -f $(API_JAVA_POM) -Dkumi.apitools.dir=$(abspath $(APITOOLS_DIR)) clean package
endif

api-check-gen: api-generate
	@if git ls-files --error-unmatch $(API_GENERATED) >/dev/null 2>&1; then \
		out="$$(git status --porcelain -- $(API_GENERATED))"; \
		if [ -n "$$out" ]; then echo "generated API code is out of date, run make api-generate and commit:"; echo "$$out"; exit 1; fi; \
	else echo "api-check-gen: generated files are not tracked yet, nothing to compare"; fi

api-release:
	@test -n "$(VERSION)" || { echo "usage: make api-release VERSION=X.Y.Z"; exit 2; }
	@$(API_ENV) $(API_SCRIPTS)/release.sh $(VERSION)

$(KUMI_CORE_CACHE)/errors.yaml:
	git clone --quiet --depth 1 --branch v$(KUMI_CORE_VERSION) $(KUMI_CORE_REPO) $(KUMI_CORE_CACHE)
