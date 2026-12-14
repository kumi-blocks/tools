.PHONY: install generate java-test java-format

export JAVA_HOME := $(or $(shell /usr/libexec/java_home -v 25 2>/dev/null),$(JAVA_HOME))

BLOCK ?= sample
SERVICE_CLASS ?= Sample
ARTIFACT ?= $(BLOCK)-service
PACKAGE ?= tech.kumi.$(BLOCK)
OUT ?= .

install:
	mvn -B -q install

generate: install
	mvn -B -q archetype:generate -DarchetypeCatalog=local \
		-DarchetypeGroupId=tech.kumi -DarchetypeArtifactId=kumi-java-service-archetype -DarchetypeVersion=0.1.0 \
		-DgroupId=tech.kumi -DartifactId=$(ARTIFACT) -Dversion=0.1.0-SNAPSHOT -Dpackage=$(PACKAGE) \
		-Dblock=$(BLOCK) -DserviceClass=$(SERVICE_CLASS) -DoutputDirectory=$(OUT)

java-test: export DOCKER_HOST ?= $(shell docker context inspect --format '{{.Endpoints.docker.Host}}')
java-test: export TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE ?= /var/run/docker.sock
java-test:
	rm -rf target/generated-sample
	$(MAKE) generate OUT=target/generated-sample
	cd target/generated-sample/$(ARTIFACT) && mvn -B verify

java-format:
	./format-templates.sh
