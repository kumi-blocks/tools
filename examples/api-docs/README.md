# api-docs (esqueleto)

Esqueleto do repositório unificado de documentação da Kumi (`kumi-blocks/api-docs`, ainda não criado). O Mintlify publica a `main`. Nenhum serviço edita este repositório à mão: o workflow `openapi-publish` de cada serviço abre o PR.

```
docs.base.json            tema, cores e as abas fixas (guias gerais)
docs.json                 gerado pelo scripts/build-nav.sh: base + uma aba por serviço
erros.mdx                 gerado: o catálogo completo de erros, de x-kumi-errors de todos os serviços
index.mdx                 página inicial
services/<serviço>/
  openapi.yaml            o spec que o binário do serviço serve (gerado do código)
  errors.mdx              gerado: códigos de erro por rota (x-kumi-error-codes) e o catálogo do serviço
  service.yaml            nome, título, prefixo na borda, versão e commit de origem
  changelog.mdx           uma <Update> por versão, a mais nova primeiro (oasdiff changelog)
  guides/*.mdx            opcional, guias do serviço, escritos à mão
scripts/build-nav.sh      monta o docs.json e as páginas de erro; CHECK=1 só confere
scripts/check.sh          vacuum, páginas geradas, arquivos, servers, operationId repetido e códigos de erro
```

## Como um serviço entra

1. O serviço chama `kumi-blocks/tools/.github/workflows/openapi-publish.yml` (exemplos em `../service-go` e `../service-java`).
2. Em todo PR para a `develop` e a `main`, o workflow exporta o contrato do binário e confere drift, lint e quebra contra `services/<serviço>/openapi.yaml` daqui. Não publica nada.
3. Só no merge do PR de release (`develop` → `main`, título `Release X.Y.Z`; a `main` é a branch de release da `release-pipeline.yml`), o workflow repete as conferências e abre o PR `docs: <serviço> <versão>` com o contrato, o `service.yaml`, a entrada no changelog e o `docs.json` regenerado.
4. O PR é aberto pelo GitHub App de release, instalado neste repositório. O CI daqui (`make check` e `mint validate`) roda nele. Com `auto-merge` (padrão), o merge sai quando o CI fica verde, e o Mintlify publica.

Cada aba de serviço tem três grupos:

- **Guias:** os `guides/*.mdx`, se existirem.
- **Referência:** gerada pelo Mintlify a partir do `openapi.yaml`, uma página por operação, sem arquivo por operação aqui.
- **Mudanças e erros:** o changelog e a tabela de erros por rota.

A aba "Guias" leva também o `erros.mdx`, o catálogo de todos os códigos com os serviços que os usam.

## Regras do `check.sh`

- O `docs.json` precisa ser o que o `build-nav.sh` gera.
- Todo serviço tem `openapi.yaml`, `service.yaml` e `changelog.mdx`.
- O `openapi.yaml` passa no vacuum com as regras do `kumi-apitools`.
- Cada caminho do servidor somado a cada caminho de operação começa com o `route_prefix` do serviço, uma vez só. O prefixo pode estar no `servers[].url` ou nos caminhos (ADR 12). Assim, o playground chama a rota que a borda serve.
- Nenhum `operationId` se repete entre serviços: as páginas do Mintlify colidiriam.
- Todo código que uma rota declara (`x-kumi-error-codes`) está no catálogo do serviço (`x-kumi-errors`).
- Um código tem o mesmo status e título em todos os serviços (os `KUMI-*` vêm do mesmo `kumi-core`).

## Versionamento

- O contrato publicado é sempre o da última release do serviço. O `service.yaml` registra a versão e o commit.
- O histórico fica no `changelog.mdx` e no git deste repositório.
- Uma versão maior da API (`/v2`) é outro arquivo de contrato no serviço e outro serviço aqui (`kura-v2`), com a sua aba. A `v1` continua publicada até ser removida.

## Uso local

`make nav`, `make check`, `make mint-validate` (instala o `mint` fixado no `package.json`) e `make dev`.

## Rodado em 2026-12-17

- **`services/exemplo`:** gerado pelo `publish.sh` a partir do spec que o exemplo huma (`../service-go`) serve. Passa no `make check` (vacuum 100/100), no `mint validate` e no `mint broken-links`.
- **Kura:** o contrato atual, escrito à mão, passa no vacuum e no oasdiff contra a `v0.2.0`. O `check.sh` daqui o reprova até o `servers` terminar em `/kura`. Na migração para o huma, o `servers` já nasce certo (ADR `10`).
