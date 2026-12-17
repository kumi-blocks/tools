package tech.kumi.exemplo;

import static org.assertj.core.api.Assertions.assertThat;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;

import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.webmvc.test.autoconfigure.AutoConfigureMockMvc;
import org.springframework.http.MediaType;
import org.springframework.test.web.servlet.MockMvc;
import org.springframework.test.web.servlet.MvcResult;
import org.springframework.test.web.servlet.RequestBuilder;
import org.springframework.web.servlet.HandlerMapping;
import tech.kumi.exemplo.errors.ErrorCode;

/**
 * The contract test: every code a route answers is declared on its operation, every catalog code is declared by some
 * route, and api/openapi/exemplo.v1.yaml is what the code serves (-Dopenapi.update=true rewrites it,
 * -Dopenapi.export=FILE writes what the code serves for CI).
 */
@SpringBootTest
@AutoConfigureMockMvc
class ContractTest {

    private static final Path SNAPSHOT = Path.of("api/openapi/exemplo.v1.yaml");

    @Autowired
    private MockMvc mvc;

    private final ObjectMapper json = new ObjectMapper();

    private JsonNode readSpec() throws Exception {
        return json.readTree(mvc.perform(get("/v1/docs/openapi")).andReturn().getResponse().getContentAsString());
    }

    @Test
    void committedSnapshotIsWhatTheCodeServes() throws Exception {
        String served = mvc.perform(get("/v1/docs/openapi.yaml")).andReturn().getResponse().getContentAsString();
        String export = System.getProperty("openapi.export");
        if (export != null) {
            Files.writeString(Path.of(export), served);
        }
        if (Boolean.getBoolean("openapi.update")) {
            Files.writeString(SNAPSHOT, served);
        }
        assertThat(Files.readString(SNAPSHOT)).as("run mvn test -Dopenapi.update=true and commit").isEqualTo(served);
    }

    @Test
    void docsServeTheSwaggerUiFromTheJar() throws Exception {
        String location = mvc.perform(get("/v1/docs/ui")).andReturn().getResponse().getRedirectedUrl();
        assertThat(location).startsWith("/v1/docs/swagger-ui/index.html");
        assertThat(mvc.perform(get("/v1/docs/swagger-ui/swagger-ui-bundle.js")).andReturn().getResponse().getStatus())
                .isEqualTo(200);
        String config = mvc.perform(get("/v1/docs/openapi/swagger-config")).andReturn().getResponse().getContentAsString();
        assertThat(config).contains("\"validatorUrl\":\"none\"").contains("/v1/docs/openapi");
    }

    @Test
    void scopesComeFromTheGeneratedSpec() throws Exception {
        JsonNode paths = readSpec().get("paths");
        assertThat(paths.at("/~1v1~1accounts~1{account_id}/get/security/0/bearerAuth/0").asString()).isEqualTo("exemplo:accounts:read");
        assertThat(paths.at("/~1v1~1transfers/post/security/0/bearerAuth/0").asString()).isEqualTo("exemplo:transfers:write");
    }

    @Test
    void everyAnsweredCodeIsDeclaredAndEveryCatalogCodeIsDocumented() throws Exception {
        Map<String, Set<String>> answered = new HashMap<>();
        List<RequestBuilder> requests = List.of(
                get("/v1/accounts/a"),
                get("/v1/accounts/z"),
                transfer("{\"from\":\"a\",\"to\":\"b\",\"amount\":5}", true),
                transfer("{\"from\":\"a\",\"to\":\"b\",\"amount\":500}", true),
                transfer("{\"from\":\"a\",\"to\":\"b\",\"amount\":0}", true),
                transfer("{\"from\":\"a\",\"to\":\"b\",\"amount\":5}", false));
        for (RequestBuilder request : requests) {
            MvcResult result = mvc.perform(request).andReturn();
            String body = result.getResponse().getContentAsString();
            if (result.getResponse().getStatus() >= 400) {
                assertThat(result.getResponse().getContentType()).isEqualTo(MediaType.APPLICATION_PROBLEM_JSON_VALUE);
                String pattern = result.getRequest().getMethod() + " "
                        + result.getRequest().getAttribute(HandlerMapping.BEST_MATCHING_PATTERN_ATTRIBUTE);
                answered.computeIfAbsent(pattern, p -> new HashSet<>()).add(json.readTree(body).get("code").asString());
            }
        }
        assertThat(answered).containsOnlyKeys("GET /v1/accounts/{account_id}", "POST /v1/transfers");
        assertThat(answered.get("POST /v1/transfers")).contains("EXEMPLO-0001", "KUMI-0001", "KUMI-0007");

        JsonNode paths = readSpec().get("paths");
        Map<String, Set<String>> declared = new HashMap<>();
        paths.properties().forEach(path -> path.getValue().properties().forEach(op -> {
            Set<String> codes = new HashSet<>();
            op.getValue().get("x-kumi-error-codes").forEach(c -> codes.add(c.asString()));
            declared.put(op.getKey().toUpperCase() + " " + path.getKey(), codes);
        }));
        List<String> undeclared = new ArrayList<>();
        answered.forEach((pattern, codes) -> codes.stream()
                .filter(c -> !declared.getOrDefault(pattern, Set.of()).contains(c))
                .forEach(c -> undeclared.add(pattern + ": " + c)));
        assertThat(undeclared).as("codes answered but not declared").isEmpty();

        Set<String> documented = new HashSet<>();
        declared.values().forEach(documented::addAll);
        List<String> undocumented = new ArrayList<>();
        for (ErrorCode code : ErrorCode.values()) {
            if (!documented.contains(code.getCode())) {
                undocumented.add(code.getCode());
            }
        }
        assertThat(undocumented).as("catalog codes no route declares").isEmpty();
    }

    private static RequestBuilder transfer(String body, boolean withKey) {
        var request = post("/v1/transfers").contentType(MediaType.APPLICATION_JSON).content(body);
        return withKey ? request.header("Idempotency-Key", "k1") : request;
    }
}
