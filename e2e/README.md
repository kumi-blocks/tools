# e2e

Teste ponta a ponta do ambiente de dev (ADR-0017): cliente → Envoy/Torii → Kura, com tenants registrados no Hashira. Só fala com o que um cliente ou um operador tem: o Envoy, a API do Hashira, o endpoint de token do emissor e a API do Grafana (Tempo).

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
| `KUMI_E2E_ISSUER_URL` | `http://$KUMI_DEV_HOST:8085` (o `dev-issuer`, com `DEV_ISSUER_HASHIRA_URL`) |
| `KUMI_E2E_GRAFANA_URL` | `http://$KUMI_DEV_HOST:3000` |
| `KUMI_E2E_CA_FILE` | CA do certificado do Envoy; vazio não verifica (o de dev é autoassinado) |
| `KUMI_E2E_UNCONTRACTED_TENANT` | `01990000-0000-7000-8000-00000000000c`, tenant estático do Torii sem o `kura`; vazio pula o caso |

Os tenants `e2e-alpha`, `e2e-beta`, `e2e-quota` e `e2e-suspended` ficam no Hashira entre execuções. No começo de cada execução o teste os cria se faltarem e os devolve ao estado esperado.

No CD, o job `e2e` do `.github/workflows/cd.yml` roda este teste depois de cada deploy no dev (push na `develop`; PR não implanta) e escreve o resultado no resumo do run.
