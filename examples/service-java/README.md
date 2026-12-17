# Exemplo: serviço Java (Spring Boot)

Hoje não há produto Java. Este é o padrão para o primeiro, igual ao do Go: **design-first**. O contrato `api/openapi/<serviço>.v1.yaml` é a fonte, e o código segue o contrato.

| Peça | Como |
|---|---|
| Código a partir do contrato | `openapi-generator` (`spring`, `interfaceOnly`): os controllers implementam as interfaces geradas, e mudança de contrato não seguida quebra o build. É o mesmo gerador que o `kumi-apitools` usa para os clientes Java (`api/gen/java`) |
| Contrato no binário | `maven-resources-plugin` copia o YAML, byte a byte, para `static/v1/docs/` no jar |
| Swagger UI na rota | `springdoc-openapi-starter-webmvc-ui` só como servidor da UI (webjar, sem CDN). `springdoc.api-docs.enabled=false`: o springdoc não gera documento a partir das anotações |
| Export no CI | `unzip -p` do YAML de dentro do jar construído. O `contract` do workflow compara com o arquivo do repositório |

Arquivos:

- **`pom-fragment.xml`:** as dependências e plugins. Para Spring Boot 4.2, springdoc 3.3.0 e openapi-generator 7.28.0 (versões do Maven Central em 2026-12-17). Para Boot 3, use springdoc 2.x.
- **`src/main/resources/application.yaml`:** a configuração do springdoc. A UI fica em `/v1/docs` e lê `../exemplo.v1.yaml`, uma URL relativa. O `forward-headers-strategy: framework` faz o redirect respeitar o `X-Forwarded-Prefix` que a borda manda. Também desliga:
  - o validador externo (`validator-url: none`);
  - o "Try it out".
- **`.github/workflows/openapi.yml`:** a chamada do template.

## Público ou protegido

- **Variável:** `API_DOCS_ENABLED=false` desliga a UI.
- **Protegida:** com Spring Security, `/v1/docs/**` exige token.
- **Pública:** `permitAll()` só em `GET /v1/docs/**`.
- **Cabeçalhos:** os mesmos do pacote Go, por `headers()` do Spring Security, principalmente a CSP com `connect-src 'self'` e `frame-ancestors 'none'`. A UI do springdoc tem script inline, então a CSP aqui precisa de `script-src 'self' 'unsafe-inline'`.

## Alternativa code-first

Se um serviço Java preferir gerar o contrato das anotações, o caminho é:

1. `springdoc.api-docs.enabled=true`;
2. um teste que grava `/v3/api-docs.yaml` em `api/openapi/<serviço>.v1.yaml`;
3. o mesmo `contract` do workflow como gate de drift, como a Lerian faz com o swaggo.

O ADR não recomenda: o contrato deixa de ser revisado antes do código, e o `errgen` e o `x-kumi-error-codes` dependem do YAML escrito à mão.

Não verificado: nenhum projeto Spring foi construído com este fragmento. Confira no primeiro serviço Java.
