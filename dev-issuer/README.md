# dev-issuer

Emissor de tokens **só para rodar um serviço local**. Um ambiente no cluster confia só no Kagi. Assina access tokens ES256 (`typ: at+jwt`, `kid` opaco, uma chave para todo tenant, como o emissor real) com uma chave derivada de uma semente pública (`DEV_ISSUER_SEED`), então qualquer um que leia este repositório consegue emitir tokens aceitos por ele. Nunca aponte um ambiente que não seja local para este JWKS.

| Comando | O que faz |
|---|---|
| `dev-issuer serve` | serve `/.well-known/jwks.json`, `/.well-known/openid-configuration`, `POST /oauth2/token` e `/healthz` em `DEV_ISSUER_ADDR` (`:8085`) |
| `dev-issuer mint --tid <uuid> --scope "<s1> <s2>"` | imprime um token; `--scope` repete ou aceita espaço/vírgula; `--caller` diz quem chama (claim `kumi_caller`: `app`, o padrão, `person`, `operator` ou `service:<nome>`); `--ttl`, `--sub`, `--client-id`, `--iss`, `--aud` opcionais |
| `dev-issuer healthcheck` | usado pelo healthcheck do compose (a imagem não tem shell) |

| Variável | Padrão |
|---|---|
| `DEV_ISSUER_SEED` | `kumi-dev-issuer-not-a-secret` |
| `DEV_ISSUER_ISSUER` | `http://dev-issuer:8085` (claim `iss`) |
| `DEV_ISSUER_AUDIENCE` | `kura` (claim `aud`) |
| `DEV_ISSUER_ADDR` | `:8085` |
| `DEV_ISSUER_PLATFORM_TENANT` | `01990000-0000-7000-8000-000000000001` (`tid` dos tokens de `/oauth2/token`) |

O JWKS publica uma chave só, com `kid` opaco (`dev-issuer-<hash da chave>`), que vale para qualquer `tid`.

O `mint` roda fora do processo com a mesma semente, então emite tokens que um `dev-issuer serve` aceita sem ser chamado:

```sh
GOWORK=off go run . mint --tid 01990000-0000-7000-8000-00000000000a --scope "kura:transactions:write"
```

Num cluster, os serviços só aceitam tokens do Kagi. Lá o token vem de um `client_credentials` no Kagi.

## Token de máquina da plataforma

`POST /oauth2/token` é um client credentials (RFC 6749 §4.4) para serviços da plataforma, como o Kanri chamando a `/v1` do Kagi. Aceita qualquer `client_id`/`client_secret` (Basic ou no form), emite `tid` = tenant da plataforma, `aud` = `audience` do form (padrão `DEV_ISSUER_AUDIENCE`), `scope` do form e validade de 1 h. Com o Kagi, só a URL do token muda.

```sh
curl -s -u platform-kanri:dev -d grant_type=client_credentials -d audience=kagi -d scope=kagi:tenants:apply http://localhost:8085/oauth2/token
```
