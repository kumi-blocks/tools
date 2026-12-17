# kumi-license (ferramenta)

Ferramenta interna que emite a licença da Kumi e, no BYOC, o `tenants.json` junto com ela (ADR 22). Não vai para o cliente. O formato, a verificação e o `Checker` ficam na lib `libs/kumi-license`. O formato do `tenants.json` é o `registry.Record` da `libs/kumi-tenancy`.

```bash
GOPRIVATE='github.com/kumi-blocks/*' GOWORK=off GOFLAGS=-mod=mod go build -o .bin/kumi-license .
```

## Chave de assinatura

A chave privada nunca fica em arquivo aberto, em repositório, em variável de ambiente ou em log. Duas fontes, e só uma por vez:

- `-key-stdin`: uma chave EC P-256 em PEM (PKCS#8 ou SEC 1) na entrada padrão. Na fase 1 do ADR 22, ela sai de um arquivo PKCS#8 cifrado: `openssl pkcs8 -in <arquivo> | kumi-license … -key-stdin`.
- a porta `kumi-keys`: `KEYS_PROVIDER=vault` com `KEYS_VAULT_ADDRESS`, `KEYS_VAULT_TOKEN` e `KEYS_VAULT_TRANSIT_MOUNT`, e o anel `LICENSE_SIGNING_RING` (padrão `kumi-license`). `-kid` escolhe a versão do anel (padrão: a mais nova); `-ensure-ring` cria o anel. O provedor `local` existe só para testes: ele lê a chave aberta do disco.

## Comandos

| Comando | O que faz |
|---|---|
| `public-key` | imprime a entrada `{"kid","kty","crv","x","y"}` da chave pública, para `libs/kumi-license/go/license/trusted_keys.json` |
| `issue` | emite só a licença (SaaS, instalação dedicada) em `-out` ou na saída padrão |
| `issue-byoc` | grava `license.jwt` e `tenants.json` em `-out-dir` (`0600`, sem sobrescrever) e imprime o resumo em JSON |
| `write-tenants` | grava só o `tenants.json`, sem chave: suspender (`-tenant-status suspended`) ou reativar um tenant |
| `verify` | confere a assinatura com as chaves embutidas (ou `-trusted-keys`) e as datas em `-at` (padrão agora); falha com a licença vencida ou ainda não válida |

Flags da licença (`issue` e `issue-byoc`): `-customer`, `-deployment-id`, `-products` e `-expires-at` obrigatórias; `-license-id` (padrão UUIDv7), `-not-before` (padrão agora), `-warn-days` (30) e `-plugins` opcionais. No BYOC, `-tenant-id` é obrigatório e precisa ser o mesmo em toda renovação: é o `tid` dos dados e o `TENANCY_TENANT_ID` do Kagi.

```bash
openssl pkcs8 -in ~/.kumi-secrets/license-signing-v1.p8 | .bin/kumi-license issue-byoc -key-stdin \
  -customer acme -deployment-id acme-prod -tenant-id 019400d2-5c1e-7a00-8000-000000000001 \
  -products kura,nagare -expires-at 2027-12-31T00:00:00Z -out-dir ./acme-prod
```

Antes de entregar a um cliente BYOC, confira com as chaves da release que ele roda:

```bash
.bin/kumi-license verify -file ./acme-prod/license.jwt -trusted-keys <trusted_keys.json da release do cliente>
```

Instalação no cliente (ADR 22, seção 6):

```bash
kubectl create secret generic kumi-license --from-file=acme-prod/license.jwt --from-file=acme-prod/tenants.json
```

## Gerar e guardar a chave real (quem opera)

Feito uma vez, por quem opera, fora de qualquer repositório. A chave aberta nunca é gravada.

1. Crie a pasta dos arquivos cifrados: `mkdir -p -m 700 ~/.kumi-secrets`.
2. Gere a chave e cifre na mesma linha. O `openssl` pede a senha no terminal; use uma senha longa e aleatória, guardada no gerenciador de senhas, porque a derivação de senha do LibreSSL do macOS é fraca contra força bruta:

   ```bash
   openssl ecparam -name prime256v1 -genkey -noout | openssl pkcs8 -topk8 -v2 aes-256-cbc -out ~/.kumi-secrets/license-signing-v1.p8 && chmod 600 ~/.kumi-secrets/license-signing-v1.p8
   ```

3. Copie o arquivo cifrado para um segundo meio (pendrive cifrado ou anexo no gerenciador de senhas). Perder a chave obriga uma release com chave nova e a atualização de todo cliente BYOC.
4. Quem preferir o `age` (derivação com scrypt) pode trocar o `openssl pkcs8` por `age -p -o …` ao cifrar e `age -d …` ao abrir; a CLI só lê a entrada padrão.
5. Imprima a chave pública:

   ```bash
   openssl pkcs8 -in ~/.kumi-secrets/license-signing-v1.p8 | .bin/kumi-license public-key -key-stdin
   ```

6. Cole a linha impressa em `libs/kumi-license/go/license/trusted_keys.json` (`{"keys": [<linha>]}`), rode `make lint test` em `libs/kumi-license` e faça o commit. Só a chave pública entra no repositório.
7. Recompile a ferramenta e confira de ponta a ponta com as chaves embutidas:

   ```bash
   openssl pkcs8 -in ~/.kumi-secrets/license-signing-v1.p8 | .bin/kumi-license issue -key-stdin -customer kumi -deployment-id smoke -products kura -expires-at 2027-01-01T00:00:00Z -out /tmp/smoke.jwt && .bin/kumi-license verify -file /tmp/smoke.jwt && rm /tmp/smoke.jwt
   ```

Rotação e revogação: ADR 22, seções 3 e 4. A próxima chave é `license-signing-v2.p8`, publicada em `trusted_keys.json` ao lado da `v1` antes de assinar qualquer licença com ela.
