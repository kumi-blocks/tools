# kumi-apitools

Ferramentas e regras de contrato que todo repo com API ou catálogo de erros usa (ADR-0009). É versionado: cada repo fixa uma versão e inclui o fragmento de Makefile.

```
VERSION              versão deste pacote; o api.mk recusa uma cópia diferente do pin
mk/api.mk            alvos api-* (include)
mk/versions.mk       versões fixas de protoc-gen-go, protoc-gen-go-grpc, oapi-codegen, oasdiff e vacuum, e o sha256 dos binários de release
config/buf.yaml      regras do buf (lint STANDARD, breaking FILE)
config/vacuum.yaml   regras do lint de OpenAPI
cmd/errgen/          valida, numera e gera os catálogos de erro (Go, Java, kumi-core)
cmd/apidocs/         monta a spec do produto e o catálogo de erros (bundle) e atualiza o manifesto (bump)
scripts/             breaking.sh, generate-go.sh, install-release.sh, release.sh, chamados pelo api.mk
```

## Uso num serviço

```make
APITOOLS_VERSION := 0.1.1
APITOOLS_REPO ?= https://github.com/kumi-blocks/tools.git
APITOOLS_CACHE := $(HOME)/.cache/kumi/tools/apitools-$(APITOOLS_VERSION)
APITOOLS_DIR ?= $(or $(wildcard ../../tools/kumi-apitools),$(APITOOLS_CACHE)/kumi-apitools)
API_BLOCK := kura
KUMI_CORE_VERSION := 0.1.0

include $(APITOOLS_DIR)/mk/api.mk

$(APITOOLS_DIR)/mk/api.mk:
	git clone --quiet --depth 1 --branch kumi-apitools/v$(APITOOLS_VERSION) $(APITOOLS_REPO) $(APITOOLS_CACHE)
```

Na pasta de trabalho vale o checkout local; fora dela, o Makefile clona a tag `kumi-apitools/v<versão>` do `kumi-tools` para o cache. O vacuum e o oasdiff vêm do binário da release no GitHub, conferido contra o sha256 fixado no `versions.mk` (macOS arm64/x86_64, Linux amd64/arm64); checksum diferente falha. Em plataforma sem sha256 fixado, o `api.mk` cai no `go install`. Para trocar a versão, atualize a versão e os sha256 a partir do `checksums.txt` da release. Com `KUMI_CORE_VERSION`, o `api.mk` usa o `errors.yaml` do `kumi-core` como base: o local, se houver, ou o da tag `v<versão>`.

| Alvo | O que faz |
|---|---|
| `api-lint` | `buf lint` e `buf format` em `api/proto`, `vacuum` em `api/openapi/*.yaml`, `errgen` no `api/errors.yaml` (inclusive códigos citados no OpenAPI) |
| `api-breaking` | compara com a última tag `v*` (ou `BREAKING_BASE`): `buf breaking`, `oasdiff breaking` e `errgen -against` |
| `api-generate` | `errgen -assign` (numera os erros sem `code` e escreve no yaml), gera `api/gen/go` e roda `go mod tidy` nele. Ao lado do código do oapi-codegen, grava `openapi.yaml` (cópia byte a byte do contrato) e `contract.gen.go` com `GetContract()`. O `GetSpec()` do oapi-codegen não serve para isso: ele muda o documento (`operationId` com maiúscula, `required: false` removido). O serviço serve e publica o `GetContract()` |
| `api-generate-java` / `api-build` | gera ou compila o Java de `api/gen/java/pom.xml`; `api-build` também compila o Go |
| `api-check-gen` | regenera e falha se o gerado commitado estiver desatualizado |
| `api-release VERSION=X.Y.Z` | mostra as tags `vX.Y.Z` e `api/gen/go/vX.Y.Z` e o `bump` do `kumi-api-docs`, sem criar nada |

Variáveis (todas com padrão): `API_DIR` (`api`), `API_ERRORS`, `API_PROTO_DIR`, `API_OPENAPI`, `API_GO_DIR`, `API_JAVA_POM`, `API_BASE_ERRORS` (catálogos de outros donos que o OpenAPI pode citar), `API_ERRGEN_OUT` (saídas do errgen; o `kumi-core` usa `-core-out` e `-conformance-out`), `API_GENERATED`, `API_RELEASE_TAG` (`v*`), `API_BLOCK`.

## Catálogo de erros

```yaml
prefix: KURA
errors:
  - {code: KURA-0001, name: insufficient_funds, status: 422, grpc: 9, title: "Insufficient funds"}
  - {name: ledger_frozen, status: 422, grpc: 9, title: "Ledger frozen"}   # sem code: o api-generate atribui KURA-0002
```

- O `code` é atribuído pelo gerador: maior número do prefixo + 1. O resto do arquivo não muda.
- Números sequenciais, sem buraco, nunca reutilizados. Nome em `snake_case`, único no arquivo. `go_name` opcional muda o nome da variável no `kumi-core`.
- O breaking reprova remover um código ou mudar nome, status HTTP, código gRPC, `go_name` ou o prefixo.

## Desenvolvimento

`make test`, `make lint`, `make build` (binários em `.bin/`). Nada aqui usa serviço com conta.
