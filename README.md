# kumi-tools

Ferramentas de desenvolvimento e de entrega da Kumi num repositório só. Serve a todos os módulos: os serviços (Kagi, Kanri, Kura, Nagare, Kiroku e Mado), as `libs`, o `kumi-helm` e o `kumi-gitops`. Nada daqui roda no ambiente do cliente.

## Objetivo

- Dar a todo repositório as mesmas regras de contrato de API e de catálogo de erros (`kumi-apitools`, ADR 10).
- Dar a todo repositório o mesmo CI, CD e release, por workflows reutilizáveis.
- Emitir a licença da Kumi e o `tenants.json` do BYOC (`kumi-license`, ADR 22).
- Emitir tokens para rodar um serviço local sem o Kagi (`dev-issuer`).

| Pasta | O que é |
|---|---|
| `kumi-apitools/` | regras e geradores de contrato e de catálogo de erros (ADR 10), versionado pelas tags `kumi-apitools/vX.Y.Z` |
| `dev-issuer/` | emissor de tokens só para rodar um serviço local (os `config/local.env` dos serviços apontam para ele); nunca para um ambiente |
| `kumi-license/` | emissão interna da licença e do `tenants.json` do BYOC (ADR 22); não vai para o cliente |
| `examples/` | um serviço Go e um serviço Java mínimos com o contrato gerado do código, e o esqueleto do repositório de docs (`api-docs`) |
| `scripts/` | os scripts que os workflows chamam (`release/`, `openapi/`), a checagem das referências entre workflows e o `set-ci-secrets.sh` |

## Rodar e testar

O repositório compila sem `go.work`. O `kumi-license` aponta as libs para `../../libs` com `replace`, então clone o repositório `libs` ao lado do `tools`.

```bash
gh auth setup-git
```

```bash
export GOPRIVATE='github.com/kumi-blocks/*'
```

```bash
make lint test
```

| Alvo | O que faz |
|---|---|
| `make lint` | lint do `kumi-apitools`, `shellcheck` nos scripts, `actionlint` nos workflows, `scripts/check-workflow-refs.sh`, e `gofmt` e `go vet` no `dev-issuer` e no `kumi-license` |
| `make test` | testes do `kumi-apitools`, dos scripts de release e de OpenAPI (baixa o `vacuum` e o `oasdiff` fixados) e `go test -race` do `dev-issuer` e do `kumi-license` |

Cada ferramenta Go também roda sozinha, de dentro da pasta dela: `GOWORK=off go test ./...`. Como usar cada uma está no README da pasta. O CI (`.github/workflows/ci.yml`) chama o `go-ci.yml` deste repositório em todo PR e push na `develop`.

## CI e CD reutilizáveis

Os workflows de `.github/workflows` são chamados pelo `ci.yml` de cada repositório:

| Workflow | O que faz |
|---|---|
| `go-ci.yml` | job `check` (lint e testes de unidade no mesmo runner, com cache de módulos, build e golangci-lint) e `integration` (alvos com Docker, em matriz) |
| `java-ci.yml` | build e testes Maven |
| `helm-ci.yml` | lint e testes dos charts |
| `cd.yml` | no push na `develop`, publica os snapshots: a imagem `:<sha>` e `:develop` e, com `go-modules`, a tag `<pasta>/vX.Y.Z-snapshot.N` de cada módulo Go aninhado; a gravação no `kumi-gitops` e a espera do Argo CD são opcionais |
| `openapi-publish.yml` | exporta o OpenAPI que o binário serve; confere drift contra o contrato, vacuum e oasdiff contra a versão publicada; só no merge do PR de release na `main`, abre o PR no repositório unificado de docs com o App de release (ADR 10; exemplos em `examples/`) |
| `release-pipeline.yml` | release por PR `develop` → `main` com `Release X.Y.Z` no título: valida, cria tags e a release do GitHub, publica os artefatos (seção [Release](#release)) |

### Regra de merge

Lint e testes rodam só no PR para a `develop` (e no PR de hotfix para a `main`). O push na `develop` só constrói e publica a imagem e promove o ambiente: não repete as verificações do PR. Por isso, antes de cada merge, quem faz o merge:

1. atualiza o branch do PR com a `develop`;
2. só faz o merge com o CI do PR verde nesse commit, ou com uma verificação local equivalente registrada no PR.

Um PR desatualizado ou vermelho não entra: nenhum CI depois do merge pega o que ele quebrar.

## Release

A regra é a mesma em todo repositório da `kumi-blocks`. Ninguém cria tag, roda `mvn deploy`, publica chart ou abre o PR da doc à mão.

- **Snapshot:** a `develop` só publica snapshots, pelo `cd.yml`. A imagem ganha `:<sha>` e `:develop`. Cada módulo Go aninhado (como os da `libs`) ganha `<pasta>/vX.Y.Z-snapshot.N`, em que `X.Y.Z` é o próximo patch da última release (`0.1.0` antes da primeira) e `N` conta os snapshots dessa base. O Go nunca escolhe um snapshot no lugar de uma versão final.
- **Final:** só a `main` publica `vX.Y.Z`, `<pasta>/vX.Y.Z` e a imagem `:X.Y.Z`, pelo `release-pipeline.yml`. O `tags.sh` e o `gomods.sh` recusam uma versão final fora da `main` e um snapshot fora da `develop`, e o job `tag-guard` falha quando alguém empurra uma tag à mão fora do branch dela.
- **Módulos Go:** as tags ficam num commit carimbo, filho do commit publicado, em que só os `require` entre módulos do mesmo repositório mudam para a versão da tag. Os branches mantêm os `replace` internos. Um serviço troca de versão das libs com `scripts/release/libs-bump.sh vX.Y.Z[-snapshot.N]`.

1. **Abrir o PR.** Abra um PR da `develop` para a `main` com o título `Release X.Y.Z`. O título é a decisão: nenhum arquivo leva a versão.
2. **Validação.** Enquanto o PR está aberto, o job `release / version` confere:
   - o formato do título;
   - se a versão é exatamente o próximo patch, minor ou major da última tag `vX.Y.Z`;
   - o branch de origem;
   - nos serviços com contrato, a mudança em `api/`: uma quebra exige major (minor enquanto a versão for 0.x), e uma adição exige pelo menos minor;
   - se nenhum `go.mod` usa pseudo-versão nem snapshot de módulo da `kumi-blocks`, nem `replace` para fora do repositório.

   O resumo do job mostra o que o merge vai gerar.
3. **Merge.** O merge é por **merge commit**, nunca squash. No merge, a esteira:
   - cria as tags (`vX.Y.Z` mais as do repo: `go/`, `java/`, `api/gen/go/`, `<chart>/`, `kumi-apitools/`);
   - cria a release do GitHub com as notas geradas;
   - publica os artefatos:

| Tipo | O que sai |
|---|---|
| serviço | a imagem da `develop` ganha a tag `X.Y.Z`, sem rebuild. A versão fica registrada no arquivo do `kumi-gitops` que o serviço passa em `gitops-file`, e abre o PR do contrato no `kumi-api-docs` |
| lib | tags Go `<pasta>/vX.Y.Z` de cada módulo aninhado (`go-modules: true`), com o proxy do Go aquecido; no Java, a versão do release entra no `pom.xml` (sem commit) e o alvo `make java-deploy` do repo publica no GitHub Packages do próprio repo. A esteira passa em `MAVEN_ARGS` o `settings.xml`, o repositório de deploy e o `-DskipTests` |
| `kumi-helm` | os charts que mudaram desde a última release, na versão do release |
| `kumi-api-docs` | a `main`, que o Mintlify publica |

O PR do contrato no `kumi-api-docs` tem merge automático quando o CI fica verde. Se o `docs-check` pedir página, guia ou rota no Torii, o PR fica aberto com a lista do que falta.

**Hotfix:**

1. Crie um branch `hotfix/<assunto>` a partir da `main`.
2. Abra o PR para a `main` com o próximo patch no título. O CI completo roda nesse PR.
3. Depois do merge, a esteira abre sozinha o PR `Back-merge X.Y.Z` da `main` para a `develop`.

**Rollback:** nenhuma tag é apagada nem movida.

- **Serviço:** reverta o commit do bot no `kumi-gitops`.
- **Lib:** lance um patch novo. No Go, marque a versão ruim com `retract` no `go.mod`.

**Proteção:** `scripts/protect-branches.sh [repo...]` aplica os rulesets de cada repositório: a `main` só muda por PR com merge commit e o check `release / version` verde, a `main` e a `develop` não são apagadas nem reescritas por force push, e uma tag publicada não muda nem é apagada. `DRY_RUN=1` mostra os payloads. O job `release / guard` continua de rede: ele falha e abre uma issue quando a `main` muda sem o merge de um PR `Release`.

Cada repositório chama o template com um `release.yml` curto. O do próprio `kumi-tools` usa `component-tags: kumi-apitools=kumi-apitools/VERSION`: a tag `kumi-apitools/vX.Y.Z` sai quando o `kumi-apitools/VERSION` muda.

### Secrets do GitHub Actions

No plano Free, secret da org não chega a repositório privado, então cada repo tem os seus. O `scripts/set-ci-secrets.sh` grava todos de uma vez:

- **Como roda:** com o `gh` logado na conta que o script confere no início.
- **De onde lê:** só de variáveis de ambiente. O ID do App vai como texto, e a chave, como caminho do `.pem`.
- **O que grava:** só os grupos cujas variáveis estão definidas, e nada vai para disco. `DRY_RUN=1` mostra o que faria.

| Variáveis | Secrets | Repos |
|---|---|---|
| `KUMI_CI_APP_ID`, `KUMI_CI_APP_KEY_FILE` | `KUMI_CI_APP_ID`, `KUMI_CI_APP_PRIVATE_KEY` | todos menos o `kumi-gitops` |
| `KUMI_RELEASE_APP_ID`, `KUMI_RELEASE_APP_KEY_FILE` | `KUMI_RELEASE_APP_ID`, `KUMI_RELEASE_APP_PRIVATE_KEY` | todos menos o `kumi-gitops` |
| `KUMI_GITOPS_APP_ID`, `KUMI_GITOPS_APP_KEY_FILE` | `KUMI_GITOPS_APP_ID`, `KUMI_GITOPS_APP_PRIVATE_KEY` | serviços e `kumi-tools` |
| `KUMI_DOCS_APP_ID`, `KUMI_DOCS_APP_KEY_FILE` (ainda não no script) | `KUMI_DOCS_APP_ID`, `KUMI_DOCS_APP_PRIVATE_KEY`: App instalado só no `api-docs`, com `contents` e `pull-requests` de escrita | serviços com API |
| `KUMI_PACKAGES_TOKEN` | `KUMI_PACKAGES_TOKEN` | repos Java que leem pacotes de outros repos |

```bash
KUMI_RELEASE_APP_ID=<id> KUMI_RELEASE_APP_KEY_FILE=<caminho do .pem> scripts/set-ci-secrets.sh
```

Repo novo entra nas listas do topo do script. Os segredos dos ambientes não passam por aqui: o `kumi-secrets` os gera no cluster (ADR 35).

## ADRs

- [04: Planos, cotas, rate limit e licença](https://github.com/kumi-blocks/architecture/blob/develop/adr/04-planos-cotas-licenca.md)
- [10: Documentação de API](https://github.com/kumi-blocks/architecture/blob/develop/adr/10-documentacao-de-api.md)
- [22: Chave de assinatura da licença e pacote do BYOC](https://github.com/kumi-blocks/architecture/blob/develop/adr/22-chave-da-licenca-e-pacote-do-byoc.md)
- [35: Segredos do ambiente](https://github.com/kumi-blocks/architecture/blob/develop/adr/35-segredos-do-ambiente.md)
