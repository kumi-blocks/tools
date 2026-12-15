# dev-issuer

Emissor de tokens **só para o compose local**. O ambiente de dev confia só no Kagi (ADR-0021); lá os tokens vêm de `make kagi-token`. Assina JWT EdDSA com uma chave derivada de uma semente pública (`DEV_ISSUER_SEED`), então qualquer um que leia este repositório consegue emitir tokens aceitos por ele. Nunca aponte um ambiente que não seja local para este JWKS.

| Comando | O que faz |
|---|---|
| `dev-issuer serve` | serve `/.well-known/jwks.json`, `/.well-known/openid-configuration`, `POST /oauth2/token` e `/healthz` em `DEV_ISSUER_ADDR` (`:8085`) |
| `dev-issuer mint --tid <uuid> --scope "<s1> <s2>"` | imprime um token; `--scope` repete ou aceita espaço/vírgula; `--ttl`, `--sub`, `--client-id`, `--iss`, `--aud` opcionais |
| `dev-issuer healthcheck` | usado pelo healthcheck do compose (a imagem não tem shell) |

| Variável | Padrão |
|---|---|
| `DEV_ISSUER_SEED` | `kumi-dev-issuer-not-a-secret` |
| `DEV_ISSUER_ISSUER` | `http://dev-issuer:8085` (claim `iss`) |
| `DEV_ISSUER_AUDIENCE` | `kura` (claim `aud`) |
| `DEV_ISSUER_ADDR` | `:8085` |
| `DEV_ISSUER_PLATFORM_TENANT` | `01990000-0000-7000-8000-000000000001` (`tid` dos tokens de `/oauth2/token`) |
| `DEV_ISSUER_TENANTS` | `01990000-0000-7000-8000-00000000000a,01990000-0000-7000-8000-00000000000b` (tenants com chave no JWKS, além da plataforma) |

O `kid` de cada token é `<tid>-v1`, o formato do Kagi, e a `kumi-auth` recusa um token cujo `kid` não seja do próprio `tid` (ADR-0013). O JWKS publica a mesma chave com um `kid` por tenant de `DEV_ISSUER_TENANTS` e do tenant da plataforma. Para usar um tenant novo, acrescente-o a `DEV_ISSUER_TENANTS`. Sem isso, o `mint` avisa no stderr e o token é recusado.

O `mint` roda fora do container com a mesma semente, por isso `make token` na raiz emite tokens que o compose aceita sem chamar o serviço:

```sh
make token TID=01990000-0000-7000-8000-00000000000a SCOPE="ledger:transactions:write"
```

`make token` é para o compose. No cluster de dev os blocos só aceitam tokens do Kagi: `make kagi-token` (neste repositório) faz `client_credentials` no Kagi e imprime só o access token. `KAGI_URL` tem como padrão `http://localhost:8110` (o `platform-kagi-auth-api` do compose); para o dev, aponte para a porta 8110 do nó. Os clientes de fixture do bootstrap (`…a.ledger-app`, `…b.ledger-app`) servem para isso.

```sh
make kagi-token KAGI_URL=http://<host do dev>:8110 CLIENT_ID=01990000-0000-7000-8000-00000000000a.ledger-app CLIENT_SECRET=<segredo> SCOPE="ledger:ledgers:read"
```

## Token de máquina da plataforma

`POST /oauth2/token` é um client credentials (RFC 6749 §4.4) para serviços da plataforma, como o resolver da `kumi-tenancy` falando com o Hashira (KUM-14). Aceita qualquer `client_id`/`client_secret` (Basic ou no form), emite `tid` = tenant da plataforma, `aud` = `audience` do form (padrão `DEV_ISSUER_AUDIENCE`), `scope` do form e validade de 1 h. Com o Kagi, só a `TENANCY_HASHIRA_TOKEN_URL` muda.

```sh
curl -s -u core-kura:dev -d grant_type=client_credentials -d audience=hashira -d scope=hashira:placement:read http://localhost:8085/oauth2/token
```
