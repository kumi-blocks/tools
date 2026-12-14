# java-service-template

Arquétipo Maven (`tech.kumi:kumi-java-service-archetype`) que gera um serviço Java na estrutura do ADR-0011, ligado aos starters `kumi-runtime`, `kumi-auth` (com `kumi-tenancy` e `kumi-core`), `kumi-store` e `kumi-events`, com o `kumi-testkit` nos testes.

```bash
make generate BLOCK=kagi SERVICE_CLASS=Kagi OUT=../../services
```

| Variável | Uso |
|---|---|
| `BLOCK` | nome do bloco: prefixo dos escopos (`<bloco>:notes:read`), dos tópicos e do pacote (`tech.kumi.<bloco>`) |
| `SERVICE_CLASS` | prefixo da classe `<SERVICE_CLASS>Application` |
| `ARTIFACT`, `PACKAGE`, `OUT` | artifactId (padrão `<bloco>-service`), pacote e pasta de saída |

O serviço gerado traz um recurso de exemplo (`notes`) que passa por todos os starters: rota com escopo, tenant do `tid` com RLS, idempotência, outbox, paginação por cursor e problem+json. Os starters precisam estar no `~/.m2` (`make java-test` na raiz).

Mudou a convenção do ADR-0011? Mude este arquétipo junto.
