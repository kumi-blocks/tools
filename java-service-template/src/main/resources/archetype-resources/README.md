# Serviço Java Kumi

Gerado do `kumi-tools/java-service-template` (ADR-0011). Estrutura: `api/spec` → `api/impl` → `usecase/<agregado>` → `repository`, com `dto`, `entity`, `mapper`, `exception` e `config`. O recurso `notes` é só exemplo: troque pelo domínio do bloco.

| Comando | O que faz |
|---|---|
| `make test` | testes com Postgres em Testcontainers e tokens do `TestTokenIssuer`, mais o `spotless:check` |
| `make java-format` | formata o código (palantir-java-format). O build falha com código sem formatar |
| `make build` | jar em `target/` |
| `make image` | imagem `kumi/<artifactId>:dev` a partir do jar |

## DTOs

DTO é `record` com `@Builder` e `@JsonProperty` em cada componente (ADR-0011). O JSON de cada DTO tem snapshot em `src/test/resources/snapshots`, conferido byte a byte pelo `DtoJsonSnapshotTest`. Ao mudar um DTO de propósito, rode o teste com `-Dkumi.snapshots.update=true` e revise o diff do snapshot.

## Configuração

As variáveis dos starters: `RUN_MODE`, `HTTP_ADDR`, `ADMIN_ADDR`, `AUTH_JWKS_URL`, `AUTH_ISSUER`, `AUTH_AUDIENCE`, `TENANCY_*`, `KAFKA_BROKERS` e `OTEL_*` (veja o README de cada lib). Do serviço: `DATABASE_JDBC_URL`, `DATABASE_USER`, `DATABASE_PASSWORD` e `MIGRATE_ON_START=true`, que roda o Flyway em cada schema de tenant (outbox e idempotência do `kumi-store` e depois `db/migration`).

## Rotas e escopos

Os escopos ficam em `config/RoutePolicyConfig`. Rota sem escopo é negada.

## Dependências

O parent e os starters vêm do GitHub Packages. O `~/.m2/settings.xml` precisa de um `server` com id `github-kumi`, o seu usuário do GitHub e um token com `read:packages`.
