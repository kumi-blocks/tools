# e2e

Teste ponta a ponta do ambiente de dev (ADR-0017): cliente → Envoy/Torii → Kura, com tenants registrados no Hashira. Só fala com o que um cliente ou um operador tem: o Envoy, a API do Hashira, o Kagi (endpoint de token e API de apps e papéis) e a API do Grafana (Tempo).

```bash
export KUMI_DEV_HOST=<host do ambiente de dev>
```

```bash
make e2e
```

| Variável | Padrão |
|---|---|
| `KUMI_DEV_HOST` | base dos endereços abaixo |
| `KUMI_E2E_EDGE_URL` | `https://$KUMI_DEV_HOST:8443` |
| `KUMI_E2E_HASHIRA_URL` | `http://$KUMI_DEV_HOST:8100` |
| `KUMI_E2E_TOKEN_SOURCE` | `kagi`; `dev-issuer` só enquanto o dev ainda confia nele (ADR-0021) |
| `KUMI_E2E_ISSUER_URL` | `http://$KUMI_DEV_HOST:8110` (API do `platform-kagi-auth-api`); com `dev-issuer`, `http://$KUMI_DEV_HOST:8085` |
| `KUMI_E2E_KAGI_CLIENT_ID` | `01990000-0000-7000-8000-000000000001.e2e`, cliente de plataforma do bootstrap de dev |
| `KUMI_E2E_KAGI_CLIENT_SECRET` | `dev-platform-e2e`, o segredo fixo do bootstrap de dev (público, como a semente do `dev-issuer`) |
| `KUMI_E2E_GRAFANA_URL` | `http://$KUMI_DEV_HOST:3000` |
| `KUMI_E2E_CA_FILE` | CA do certificado do Envoy; vazio não verifica (o de dev é autoassinado) |
| `KUMI_E2E_UNCONTRACTED_TENANT` | `01990000-0000-7000-8000-00000000000c`, tenant estático do Torii sem o `kura`; vazio pula o caso |

## Tokens

Com `kagi` (ADR-0021), o token de plataforma é um `client_credentials` do cliente `KUMI_E2E_KAGI_CLIENT_ID` (`hashira:tenants:read`, `hashira:tenants:write`, `kagi:tenants:write`). Para cada tenant que um caso usa, uma vez por execução, o teste:

1. pede um app admin ao Kagi (`POST /v1/tenants/{tenant_id}/admin-apps`, papel `tenant-admin`);
2. apaga os apps `e2e-*` do tenant com mais de 1 h, deixados por uma execução que morreu;
3. garante o papel `e2e-ledger` com os escopos `ledger:*` que os casos usam (reaproveita o que já existe);
4. cria o app `e2e-<execução>` com esse papel e pede a ele tokens com os escopos de cada caso.

No fim da execução, apaga o app da execução e o app admin de cada tenant. O tenant estático sem o `kura` (`KUMI_E2E_UNCONTRACTED_TENANT`) recebe o token do mesmo jeito: é um tenant estático do Kagi.

Os tenants `e2e-alpha`, `e2e-beta`, `e2e-quota` e `e2e-suspended` ficam no Hashira entre execuções. No começo de cada execução o teste os cria se faltarem e os devolve ao estado esperado.

O workflow reutilizável `.github/workflows/e2e.yml` roda este teste no runner self-hosted e escreve o resultado no resumo do run. O job `e2e` do `cd.yml` o chama depois de cada deploy no dev (push na `develop`; PR não implanta), e o `ci.yml` deste repositório o chama num push na `develop` que muda `e2e/`, o `cd.yml` ou o `e2e.yml`, contra o que já está implantado.
