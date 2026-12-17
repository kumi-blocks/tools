APITOOLS_VERSION := 0.1.1
APITOOLS_REPO ?= https://github.com/kumi-blocks/tools.git
APITOOLS_CACHE := $(HOME)/.cache/kumi/tools/apitools-$(APITOOLS_VERSION)
APITOOLS_DIR ?= $(or $(wildcard ../tools/kumi-apitools),$(APITOOLS_CACHE)/kumi-apitools)

include $(APITOOLS_DIR)/mk/api.mk

$(APITOOLS_DIR)/mk/api.mk:
	git clone --quiet --depth 1 --branch kumi-apitools/v$(APITOOLS_VERSION) $(APITOOLS_REPO) $(APITOOLS_CACHE)

.DEFAULT_GOAL := check
.PHONY: nav check mint-validate dev

nav:
	./scripts/build-nav.sh

check: $(VACUUM)
	VACUUM=$(VACUUM) VACUUM_RULESET=$(API_CONFIG)/vacuum.yaml ./scripts/check.sh
	bash -n scripts/*.sh

mint-validate:
	npm ci --no-audit --no-fund
	npx mint validate
	npx mint broken-links

dev:
	npx mint dev --no-open
