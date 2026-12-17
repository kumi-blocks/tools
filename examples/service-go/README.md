# Exemplo: serviço Go (Kura)

Design-first, como o Kura já é: o contrato `api/openapi/kura-ledger.v1.yaml` é a fonte, e o oapi-codegen gera servidor e cliente em `api/gen/go`. Nada aqui foi ligado no Kura. Estes são os passos.

## 1. Contrato embutido (kumi-apitools 0.2.0)

Fixe `APITOOLS_VERSION := 0.2.0` e rode `make api-generate`. O pacote `ledgerrest` ganha `openapi.yaml` e `contract.gen.go` com `GetContract()`, a cópia byte a byte do contrato. O `api-check-gen` passa a cobrir a cópia.

Não use `GetSpecJSON()` nem `GetSpec()` para servir ou publicar: o oapi-codegen muda o documento que embute (`listAccounts` vira `ListAccounts`, e `required: false` some). O `contract.go` do Kura continua lendo `GetSpec()` para as rotas e os escopos. O `ToMethodName` aceita os dois formatos, então nada muda ali. O `auth.NewRoutePolicyFromOpenAPI(ledgerrest.GetContract(), "bearerAuth")` também funciona, porque lê YAML.

## 2. Subcomando `openapi`

O workflow exporta o que o binário serve, não o arquivo do repositório:

```go
// cmd/core-kura/main.go, antes de subir o runtime
if len(os.Args) > 1 && os.Args[1] == "openapi" {
	_, err := os.Stdout.Write(ledgerrest.GetContract())
	if err != nil {
		os.Exit(1)
	}
	return
}
```

## 3. Swagger UI na rota

Com `github.com/kumi-blocks/libs/kumi-apidocs/go/apidocs`, no `httpkit.NewRouter`, antes de `mux.Handle("/v1/", ...)`:

```go
docs, err := apidocs.NewHandler(ledgerrest.GetContract(), apidocs.WithTitle("Kura Ledger API"))
if err != nil {
	return nil, err
}
switch cfg.APIDocsMode {
case "public":
	err = apidocs.Mount(mux, "/v1/docs", docs)
case "protected":
	err = apidocs.Mount(mux, "/v1/docs", authenticate(docs))
}
```

A borda serve `/ledger/v1/docs` e tira o `/ledger`. A página usa só URLs relativas, então funciona dos dois lados. No modo `protected`, `GET /v1/docs/` e `GET /v1/docs` entram em `authenticatedOnly` na `RoutePolicy`.

## 4. CI

`.github/workflows/openapi.yml`:

- **No PR:** só a verificação, sem publicar:
  - drift entre o `openapi` do binário e o contrato;
  - vacuum;
  - oasdiff contra a versão em `kumi-blocks/api-docs`.
- **Na tag `v*`:** abre o PR `docs: kura X.Y.Z` no repositório de docs, com merge automático quando o CI de lá passar.

O `api-breaking` do `api.mk` continua comparando com a última tag do próprio repo. O workflow compara com o que está publicado.

## Antes da primeira publicação

`servers` do contrato do Kura é `https://api.kumi.dev`, sem o `/ledger`. O `check.sh` do repositório de docs reprova isso: o playground do Mintlify chamaria uma rota que a borda não serve. O contrato precisa de `https://api.kumi.dev/ledger`.
