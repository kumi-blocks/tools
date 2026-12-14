.PHONY: test build image java-format run

export JAVA_HOME := $(or $(shell /usr/libexec/java_home -v 25 2>/dev/null),$(JAVA_HOME))
JAVA := $(if $(JAVA_HOME),$(JAVA_HOME)/bin/java,java)

test: export DOCKER_HOST ?= $(shell docker context inspect --format '{{.Endpoints.docker.Host}}')
test: export TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE ?= /var/run/docker.sock
test:
	mvn -B verify

build:
	mvn -B -DskipTests package

run: export KUMI_ENV ?= local
run: build
	"$(JAVA)" -jar target/${artifactId}.jar

image: build
	docker build -t kumi/${artifactId}:dev .

java-format:
	mvn -B -q spotless:apply
