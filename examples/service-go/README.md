# Exemplo: serviço Go code-first (huma)

Serviço mínimo que mostra o padrão: o OpenAPI é **gerado do código Go** com o [huma](https://github.com/danielgtaylor/huma) e nunca escrito à mão. É um módulo Go testável que depende das libs pelo checkout irmão (`../../../libs`), como os serviços.

| Arquivo | O que mostra |
|---|---|
| `internal/httpapi/api.go` | `NewConfig` (padrão de todo serviço: OpenAPI 3.1, sem as rotas `/docs`, `/openapi` e `/schemas` do huma, sem `$schema` nos bodies), o bloco `x-kumi-scopes` com quem pode chamar cada escopo e em qual tenant (sem ele o `kumi-auth` não sobe, ADR 42) e `NewAPI` (cada operação com escopo em `Security`, `x-kumi-surface` e os erros declarados com `apierr.Declare`) |
| `internal/httpapi/router.go` | a política da `kumi-auth` montada do spec gerado (`auth.NewRoutePolicyFromOpenAPI(ExportSpec(), "bearerAuth")`), o `authMux` que põe a cadeia de auth em cada rota que o huma registra e o Swagger UI do `kumi-openapi` (`apidocs`) em `/v1/docs` (`public`, `protected` ou `off`) |
| `internal/errcodes` | o catálogo do produto em Go (`errs.Define`), no lugar do `api/errors.yaml` |
| `internal/httpapi/contract_test.go` | o teste de contrato (ver abaixo) |
| `cmd/exemplo` | `exemplo openapi` imprime o spec que o binário serve, para o CI |
| `api/openapi/exemplo.v1.yaml` | o snapshot commitado do spec gerado: a mudança de contrato aparece no diff do PR, e o gate de drift do workflow compara com ele |
| `.github/workflows/openapi.yml` | a chamada do `openapi-publish` |

## Erros no spec

- O catálogo é tipado: `errs.Definition` do `kumi-core` (código, status, título).
- O `apierr.Install(api, catalogo)` faz duas coisas:
  - toda resposta de erro do huma (validação, erro do handler, 500) vira `application/problem+json` com o `code` do catálogo;
  - toda operação ganha, por status, o schema `Problem`, o `enum` dos códigos e um exemplo de cada.
- A cadeia de auth entra sozinha em toda rota: `KUMI-0001`, `0002`, `0004`, `0012`, `0013`, `0014`, `0015`. `KUMI-0016` e `KUMI-0017` entram assim que o `kumi-core` os definir.
- Código declarado fora do catálogo faz o registro da rota falhar.
- O documento leva `x-kumi-errors` (o catálogo) e cada operação leva `x-kumi-error-codes`. O repositório de docs gera delas a tabela por rota e o catálogo completo.

## Teste de contrato

`TestEveryAnsweredCodeIsDeclared` passa pela cadeia real (`kumi-auth` com o emissor do `kumi-testkit`, tenancy, huma), com o `apierr.Recorder` em volta do roteador, e falha em dois casos:

- quando uma rota devolve código que a operação não declara (`FindUndeclared`);
- quando há código do catálogo que nenhuma rota declara (`FindUndocumented`).

`TestCommittedSpecIsWhatTheCodeServes` falha se o snapshot estiver velho. `go test ./internal/httpapi -run TestCommittedSpec -update` o regenera.

## Rodar

Com o checkout irmão das libs contendo `kumi-openapi`:

```bash
go test -race ./...
```

```bash
go run ./cmd/exemplo openapi
```

Fora do workspace, troque os `replace` do `go.mod` por versões das libs.
