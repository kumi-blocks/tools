# api-docs (esqueleto)

Esqueleto do repositório unificado de documentação da Kumi (`kumi-blocks/api-docs`, ainda não criado). O Mintlify publica a `main`. Nenhum serviço edita este repositório à mão: o workflow `openapi-publish` de cada serviço abre o PR.

```
docs.base.json            tema, cores e as abas fixas (guias gerais)
docs.json                 gerado pelo scripts/build-nav.sh: base + uma aba por serviço
index.mdx                 página inicial
services/<serviço>/
  openapi.yaml            o contrato que o binário do serviço serve, byte a byte
  service.yaml            nome, título, prefixo na borda, versão e commit de origem
  changelog.mdx           uma <Update> por versão, a mais nova primeiro (oasdiff changelog)
  guides/*.mdx            opcional, guias do serviço, escritos à mão
scripts/build-nav.sh      monta o docs.json; CHECK=1 só confere
scripts/check.sh          vacuum, navegação, arquivos, servers e operationId repetido
```

## Como um serviço entra

1. O serviço chama `kumi-blocks/tools/.github/workflows/openapi-publish.yml` (exemplos em `../service-go` e `../service-java`).
2. Na tag de release, o workflow:
   - exporta o contrato do binário;
   - confere drift, lint e quebra contra `services/<serviço>/openapi.yaml` daqui;
   - abre o PR `docs: <serviço> <versão>` com o contrato, o `service.yaml`, a entrada no changelog e o `docs.json` regenerado.
3. O CI daqui (`make check` e `mint validate`) roda no PR. Com `auto-merge`, o merge sai quando o CI fica verde, e o Mintlify publica.

Cada aba de serviço tem três grupos:

- **Guias:** os `guides/*.mdx`, se existirem.
- **Referência:** gerada pelo Mintlify a partir do `openapi.yaml`, uma página por operação, sem arquivo por operação aqui.
- **Changelog.**

## Regras do `check.sh`

- O `docs.json` precisa ser o que o `build-nav.sh` gera.
- Todo serviço tem `openapi.yaml`, `service.yaml` e `changelog.mdx`.
- O `openapi.yaml` passa no vacuum com as regras do `kumi-apitools`.
- Todo `servers[].url` termina com o `route_prefix` do serviço. Assim, o playground chama a rota que a borda serve.
- Nenhum `operationId` se repete entre serviços: as páginas do Mintlify colidiriam.

## Versionamento

- O contrato publicado é sempre o da última release do serviço. O `service.yaml` registra a versão e o commit.
- O histórico fica no `changelog.mdx` e no git deste repositório.
- Uma versão maior da API (`/v2`) é outro arquivo de contrato no serviço e outro serviço aqui (`ledger-v2`), com a sua aba. A `v1` continua publicada até ser removida.

## Uso local

`make nav`, `make check`, `make mint-validate` (instala o `mint` fixado no `package.json`) e `make dev`. O `services/exemplo` foi gerado pelo `publish.sh` a partir de `scripts/openapi/testdata/v1.yaml` do `tools`.

## Rodado contra o Kura (2026-12-17)

`scripts/openapi/check.sh` com o contrato do Kura do `develop` e o `kumi-apitools` deste branch:

- **Drift:** nenhum. O binário serve o `GetContract()`, igual ao YAML.
- **Vacuum:** 100/100.
- **oasdiff contra `v0.2.0`:** sem quebra; changelog com `timezone`, `closes` e transações agendadas.
- **`publish.sh` com `mint validate` e `mint broken-links`:** passam.
- **`check.sh`:** reprova o Kura até o contrato declarar `servers: https://api.kumi.dev/ledger`.

Exportar pelo `GetSpecJSON()` do oapi-codegen dá drift (`operationId` com maiúscula, `required: false` removido). Foi isso que levou ao `GetContract()`.
