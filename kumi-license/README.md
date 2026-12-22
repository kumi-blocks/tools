# kumi-license (ferramenta)

Ferramenta interna que assina a licença da Kumi com a chave offline (ADR 22 e 39). O Kanri monta as claims e o `tenants.json` a partir do contrato e guarda o que foi emitido. Não vai para o cliente. O formato, a verificação e o `Checker` ficam na lib `libs/kumi-license`. O formato do `tenants.json` é o `registry.Record` da `libs/kumi-tenancy`, e só o `registry.EncodeFile` o escreve: a licença leva o hash dos bytes dele.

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
| `sign` | assina o rascunho do Kanri (`-draft draft.zip`, com `claims.json` e, no BYOC, `tenants.json`) e grava o token em `-out` ou na saída padrão. Confere antes o hash do `tenants.json` e recusa um rascunho com claim desconhecida |
| `issue` | assina uma licença montada pelas flags, em `-out` ou na saída padrão: desenvolvimento e o que ainda não tem contrato no Kanri |
| `verify` | confere a assinatura com as chaves embutidas (ou `-trusted-keys`) e as datas em `-at` (padrão agora); falha com a licença vencida ou ainda não válida. Com `-tenants-file`, confere também o par; sem ele, avisa se a licença tem `registry_sha256` |

## Assinar uma licença do Kanri

1. Baixe o rascunho: `GET /kanri/v1/tenants/{id}/licenses/draft`.
2. Assine com a chave offline:

   ```bash
   openssl pkcs8 -in ~/.kumi-secrets/license-signing-v1.p8 | .bin/kumi-license sign -key-stdin -draft draft.zip -out license.jwt
   ```

3. Registre o token: `POST /kanri/v1/tenants/{id}/licenses/register`. Se o contrato mudou depois do rascunho, o Kanri recusa, e é preciso outro.
4. O cliente baixa o pacote do Kanri. Antes de entregar por canal privado, confira o par com as chaves da release que ele roda:

   ```bash
   .bin/kumi-license verify -file license.jwt -tenants-file tenants.json -trusted-keys <trusted_keys.json da release do cliente>
   ```

Mudar estado, produto ou limite no `tenants.json` exige licença nova: o arquivo editado à mão deixa de bater, até por um espaço. Os dois arquivos trocam juntos:

```bash
kubectl create secret generic kumi-license --from-file=license.jwt --from-file=tenants.json --dry-run=client -o yaml | kubectl apply -f -
```

## Licença de desenvolvimento

Com `TENANCY_FEED=file`, a licença leva o hash do `config/tenants.json` do repositório, então cada repositório tem a sua, e ela precisa ser emitida de novo quando o arquivo muda. A chave é descartável, e o binário `kumi_dev` confia nela por `LICENSE_DEV_TRUSTED_KEYS_FILE`:

```bash
.bin/kumi-license issue -key-stdin -customer dev -deployment-id dev -products kura -tenants-file ../../kura/config/tenants.json \
  -expires-at 2099-12-31T00:00:00Z -out license.jwt < dev-key.pem
```

Flags do `issue`: `-customer`, `-deployment-id` (só um rótulo), `-products` e `-expires-at` obrigatórias; `-tenants-file`, `-license-id` (padrão UUIDv7), `-not-before` (padrão agora) e `-warn-days` (30) opcionais. Sem `-tenants-file`, a licença só serve onde o registro vem do Kanri (`TENANCY_FEED=kafka`).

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

6. Cole a linha impressa em `libs/kumi-license/go/license/trusted_keys.json` (`{"keys": [<linha>, <linha>]}`), rode `make lint test` em `libs/kumi-license` e faça o commit. Só a chave pública entra no repositório.
7. Recompile a ferramenta e confira de ponta a ponta com as chaves embutidas:

   ```bash
   openssl pkcs8 -in ~/.kumi-secrets/license-signing-v1.p8 | .bin/kumi-license issue -key-stdin -customer kumi -deployment-id smoke -products kura -expires-at 2027-01-01T00:00:00Z -out /tmp/smoke.jwt && .bin/kumi-license verify -file /tmp/smoke.jwt && rm /tmp/smoke.jwt
   ```

Rotação e revogação: ADR 22, seções 3 e 4. A chave reserva (ADR 39, seção 3) é a `license-signing-v2.p8`: os mesmos passos, com a privada guardada só offline e a pública em `trusted_keys.json` ao lado da `v1`. Ainda não foi gerada.
