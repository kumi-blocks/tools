# Exemplo: serviço Java (Spring Boot), code-first

Hoje não há produto Java. Este é o padrão para o primeiro, igual ao do Go: **code-first**. O springdoc gera o OpenAPI dos controllers; `api/openapi/exemplo.v1.yaml` é o snapshot commitado, revisado no diff do PR, e o CI falha se o código servir outra coisa.

| Peça | Como |
|---|---|
| Documento | `springdoc-openapi-starter-webmvc-ui` 3.3.0 (Spring Boot 4.2), OpenAPI 3.1, chaves ordenadas (`writer-with-order-by-keys`) para o snapshot ser estável |
| Escopo por rota | `@Operation(security = @SecurityRequirement(name = "bearerAuth", scopes = "..."))`, um escopo por operação, como o `NewRoutePolicyFromOpenAPI` exige |
| Erros | `errors/ErrorCode` (catálogo), `KumiException`, `ProblemAdvice` (`@RestControllerAdvice` que responde `application/problem+json` RFC 9457 com `code` e `errors`), `@DeclaredErrors` por operação |
| Erros no spec | `ErrorDocsCustomizer`: por status, `allOf[Problem, enum dos códigos]`, um exemplo por código e `x-kumi-error-codes` (a cadeia comum mais os declarados); `x-kumi-errors` com o catálogo. Mesmo formato do `apierr` (`kumi-openapi`) em Go, então as páginas de erro do repo de docs servem aos dois |
| Swagger UI | webjar do springdoc, sem CDN. UI em `/v1/docs/ui` (arquivos em `/v1/docs/swagger-ui/`), documento em `/v1/docs/openapi` e `/v1/docs/openapi.yaml`. Validador externo e "Try it out" desligados |
| Teste de contrato | `ContractTest`: snapshot igual ao servido, escopos no spec, todo código respondido declarado na rota (pelo `BEST_MATCHING_PATTERN`), todo código do catálogo declarado em alguma rota, UI servida do jar |
| Export no CI | `mvn test -Dtest=ContractTest -Dopenapi.export=target/openapi.yaml` e `cat`; o `contract` do workflow é o snapshot |

Comandos:

- `mvn test`: roda o teste de contrato;
- `mvn test -Dopenapi.update=true`: regrava o snapshot depois de mudar a API.

## Público ou protegido

- **Variável:** `API_DOCS_ENABLED=false` desliga a UI e o documento.
- **Protegida:** com Spring Security, `/v1/docs/**` exige token.
- **Pública:** `permitAll()` só em `GET /v1/docs/**`.
- **Cabeçalhos:** os mesmos do pacote Go (`kumi-openapi/apidocs`), por `headers()` do Spring Security, principalmente a CSP com `connect-src 'self'` e `frame-ancestors 'none'`. A página do springdoc tem script inline, então a CSP aqui precisa de `script-src 'self' 'unsafe-inline'`.
- **Prefixo:** a borda tira `/exemplo` e manda `X-Forwarded-Prefix`; `forward-headers-strategy: framework` faz o redirect da UI manter o prefixo. Isso não é coberto pelo MockMvc, porque o filtro só entra com o servidor real.

## Diferenças em relação ao Go

- O springdoc não marca `required` nem `additionalProperties: false` sozinho, como o huma faz. Use `@Schema(requiredMode = REQUIRED)` nos campos obrigatórios, ou um `OpenApiCustomizer` que marque os componentes `record`. Sem isso, o contrato publicado promete menos do que o serviço cumpre.
- O catálogo é um `enum` local. O catálogo comum (`KUMI-*`) vive em Go, no `kumi-core/go/errs`; as libs Java foram removidas. Quando houver produto Java, o catálogo comum precisa ser publicado para Java, gerado do Go, ou copiado com teste que compare.

Verificado em 2026-12-17: `mvn test` com Spring Boot 4.2.0, springdoc 3.3.0 e JDK local; o `scripts/openapi/check.sh` sobre o export não acha drift e o lint (vacuum) passa.
