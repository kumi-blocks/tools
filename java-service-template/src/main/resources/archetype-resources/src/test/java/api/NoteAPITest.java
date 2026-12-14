package ${package}.api;

import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.header;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.webmvc.test.autoconfigure.AutoConfigureMockMvc;
import org.springframework.http.MediaType;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import org.springframework.test.web.servlet.MockMvc;
import ${package}.config.RoutePolicyConfig;
import tech.kumi.testkit.auth.TestTokenIssuer;
import tech.kumi.testkit.container.PostgresTestContainer;

@SpringBootTest
@AutoConfigureMockMvc
class NoteAPITest {

    private static final String TENANT = "01900000-0000-7000-8000-000000000001";
    private static final TestTokenIssuer ISSUER = new TestTokenIssuer();

    @Autowired
    private MockMvc mvc;

    @DynamicPropertySource
    static void registerProperties(DynamicPropertyRegistry registry) {
        PostgresTestContainer.registerDataSource(registry);
        ISSUER.registerAuthProperties(registry);
        registry.add("TENANCY_TENANTS", () -> TENANT + "=tenant_one");
        registry.add("RUN_MODE", () -> "api");
        registry.add("ADMIN_ADDR", () -> "127.0.0.1:0");
        registry.add("MIGRATE_ON_START", () -> "true");
    }

    @AfterAll
    static void closeIssuer() {
        ISSUER.close();
    }

    @Test
    void createReadAndListNotes() throws Exception {
        String write = ISSUER.buildAuthorization(TENANT, RoutePolicyConfig.SCOPE_NOTES_WRITE);
        String read = ISSUER.buildAuthorization(TENANT, RoutePolicyConfig.SCOPE_NOTES_READ);

        String body = mvc.perform(post("/v1/notes")
                        .header("Authorization", write)
                        .header("Idempotency-Key", "k1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"text\":\"hello\"}"))
                .andExpect(status().isCreated())
                .andExpect(jsonPath("$.text").value("hello"))
                .andReturn()
                .getResponse()
                .getContentAsString();
        String id = body.replaceAll(".*\"id\":\"([^\"]+)\".*", "$1");

        mvc.perform(post("/v1/notes")
                        .header("Authorization", write)
                        .header("Idempotency-Key", "k1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"text\":\"hello\"}"))
                .andExpect(status().isCreated())
                .andExpect(header().string("Idempotent-Replayed", "true"))
                .andExpect(jsonPath("$.id").value(id));
        mvc.perform(post("/v1/notes")
                        .header("Authorization", write)
                        .header("Idempotency-Key", "k1")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"text\":\"other\"}"))
                .andExpect(status().isUnprocessableContent())
                .andExpect(jsonPath("$.code").value("KUMI-0008"));
        mvc.perform(get("/v1/notes/" + id).header("Authorization", read))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.id").value(id));
        mvc.perform(get("/v1/notes?limit=1").header("Authorization", read))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.data[0].id").value(id))
                .andExpect(jsonPath("$.page.has_more").value(false));
    }

    @Test
    void contractErrorsAreProblems() throws Exception {
        String read = ISSUER.buildAuthorization(TENANT, RoutePolicyConfig.SCOPE_NOTES_READ);

        mvc.perform(get("/v1/notes"))
                .andExpect(status().isUnauthorized())
                .andExpect(jsonPath("$.code").value("KUMI-0002"));
        mvc.perform(post("/v1/notes")
                        .header("Authorization", read)
                        .header("Idempotency-Key", "k2")
                        .contentType(MediaType.APPLICATION_JSON)
                        .content("{\"text\":\"x\"}"))
                .andExpect(status().isForbidden())
                .andExpect(jsonPath("$.code").value("KUMI-0004"));
        mvc.perform(get("/v1/notes/01900000-0000-7000-8000-0000000000ff").header("Authorization", read))
                .andExpect(status().isNotFound())
                .andExpect(jsonPath("$.code").value("KUMI-0005"));
        mvc.perform(get("/v1/notes?limit=500").header("Authorization", read))
                .andExpect(status().isBadRequest())
                .andExpect(jsonPath("$.errors[0].field").value("limit"));
        mvc.perform(get("/v1/notes")
                        .header(
                                "Authorization",
                                ISSUER.buildAuthorization(
                                        "01900000-0000-7000-8000-000000000009", RoutePolicyConfig.SCOPE_NOTES_READ)))
                .andExpect(status().isUnauthorized())
                .andExpect(jsonPath("$.code").value("KUMI-0013"));
    }
}
