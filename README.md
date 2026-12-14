# kumi-tools

Ferramentas de desenvolvimento da Kumi num repositório só.

| Pasta | O que é |
|---|---|
| `kumi-apitools/` | regras e geradores de contrato e de catálogo de erros (ADR-0009), versionado pelas tags `kumi-apitools/vX.Y.Z` |
| `dev-issuer/` | emissor de tokens só para desenvolvimento local |
| `java-service-template/` | arquétipo Maven de serviço Java (ADR-0011) |
| `smoke/` | teste de fumaça de Postgres, Redpanda e telemetria |
| `e2e/` | teste ponta a ponta do ambiente de dev: cliente → Envoy/Torii → Kura, com tenants do Hashira (`make e2e`, ADR-0017) |
| `chaos/outbox-crash/` | caos do outbox contra o compose local; precisa da raiz do workspace (`-root`), onde fica o `deploy/` |

## Build fora do workspace

O repositório compila e testa sozinho, sem o `go.work` e sem a raiz do workspace.

```bash
gh auth setup-git
```

```bash
export GOPRIVATE='github.com/kumi-labs/*'
```

Os artefatos Java vêm do GitHub Packages. O `~/.m2/settings.xml` precisa de um `server` com id `github-kumi` e um token com `read:packages` (`write:packages` para publicar):

```xml
<settings>
  <servers>
    <server>
      <id>github-kumi</id>
      <username>SEU_USUARIO_GITHUB</username>
      <password>${env.GITHUB_TOKEN}</password>
    </server>
  </servers>
</settings>
```

```bash
make lint test
```

```bash
make java-test
```
