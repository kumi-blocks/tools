# dev-issuer

Emissor de tokens **só para desenvolvimento local**, até o Kagi (KUM-34/57) existir. Assina JWT EdDSA com uma chave derivada de uma semente pública (`DEV_ISSUER_SEED`), então qualquer um que leia este repositório consegue emitir tokens aceitos por ele. Nunca aponte um ambiente que não seja local para este JWKS.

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
| `DEV_ISSUER_HASHIRA_URL` | vazio. Com a URL da API do Hashira, o JWKS publica também os tenants registrados lá. A lista é renovada em segundo plano a cada 5 s e o JWKS nunca espera o Hashira (o Hashira valida essa consulta com este JWKS); o `/oauth2/token` aceita `tenant_id` de um deles e, para um tenant que ainda não está na lista, consulta o Hashira uma vez |

O `kid` de cada token é `<tid>-v1`, o formato do Kagi, e a `kumi-auth` recusa um token cujo `kid` não seja do próprio `tid` (ADR-0013). O JWKS publica a mesma chave com um `kid` por tenant de `DEV_ISSUER_TENANTS` e do tenant da plataforma. Para usar um tenant novo (um provisionado pelo Hashira, por exemplo), acrescente-o a `DEV_ISSUER_TENANTS`. Sem isso, o `mint` avisa no stderr e o token é recusado.

O `mint` roda fora do container com a mesma semente, por isso `make token` na raiz emite tokens que o compose aceita sem chamar o serviço:

```sh
make token TID=01990000-0000-7000-8000-00000000000a SCOPE="ledger:transactions:write"
```

## Token de máquina da plataforma

`POST /oauth2/token` é um client credentials (RFC 6749 §4.4) para serviços da plataforma, como o resolver da `kumi-tenancy` falando com o Hashira (KUM-14). Aceita qualquer `client_id`/`client_secret` (Basic ou no form), emite `tid` = tenant da plataforma, `aud` = `audience` do form (padrão `DEV_ISSUER_AUDIENCE`), `scope` do form e validade de 1 h. Quando o Kagi existir, só a `TENANCY_HASHIRA_TOKEN_URL` muda.

Com `tenant_id` no form, o `tid` é esse tenant, desde que o JWKS o publique (`DEV_ISSUER_TENANTS` ou o Hashira); outro tenant recebe `invalid_request`. O teste ponta a ponta (`e2e/`) pede os tokens dos tenants assim.

```sh
curl -s -u core-kura:dev -d grant_type=client_credentials -d audience=hashira -d scope=hashira:placement:read http://localhost:8085/oauth2/token
```
