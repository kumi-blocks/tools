package tech.kumi.exemplo.errors;

import io.swagger.v3.oas.models.Components;
import io.swagger.v3.oas.models.OpenAPI;
import io.swagger.v3.oas.models.Operation;
import io.swagger.v3.oas.models.examples.Example;
import io.swagger.v3.oas.models.media.ArraySchema;
import io.swagger.v3.oas.models.media.Content;
import io.swagger.v3.oas.models.media.IntegerSchema;
import io.swagger.v3.oas.models.media.MediaType;
import io.swagger.v3.oas.models.media.ObjectSchema;
import io.swagger.v3.oas.models.media.Schema;
import io.swagger.v3.oas.models.media.StringSchema;
import io.swagger.v3.oas.models.responses.ApiResponse;
import io.swagger.v3.oas.models.responses.ApiResponses;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import org.springdoc.core.customizers.GlobalOpenApiCustomizer;
import org.springdoc.core.customizers.GlobalOperationCustomizer;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;
import org.springframework.web.method.HandlerMethod;

/**
 * Documents, on every operation, the problem schema per status with the enum of the codes it can return and one
 * example per code: the chain plus {@link DeclaredErrors}. Writes x-kumi-error-codes per operation and the catalog in
 * x-kumi-errors, the same extensions the Go services write.
 */
@Component
public class ErrorDocsCustomizer implements GlobalOperationCustomizer, GlobalOpenApiCustomizer {

    public static final String CODES_EXTENSION = "x-kumi-error-codes";
    public static final String CATALOG_EXTENSION = "x-kumi-errors";
    private static final String PROBLEM = "application/problem+json";

    @Override
    public Operation customize(Operation operation, HandlerMethod handlerMethod) {
        Set<ErrorCode> codes = new LinkedHashSet<>(ErrorCode.CHAIN);
        DeclaredErrors declared = handlerMethod.getMethodAnnotation(DeclaredErrors.class);
        if (declared != null) {
            codes.addAll(Arrays.asList(declared.value()));
        }
        Map<Integer, List<ErrorCode>> byStatus = new TreeMap<>();
        codes.forEach(c -> byStatus.computeIfAbsent(c.getStatus(), s -> new ArrayList<>()).add(c));
        ApiResponses responses = operation.getResponses() == null ? new ApiResponses() : operation.getResponses();
        byStatus.forEach((status, group) -> responses.addApiResponse(String.valueOf(status), buildResponse(status, group)));
        operation.setResponses(responses);
        operation.addExtension(CODES_EXTENSION, codes.stream().map(ErrorCode::getCode).sorted().toList());
        return operation;
    }

    private ApiResponse buildResponse(int status, List<ErrorCode> group) {
        group.sort(Comparator.comparing(ErrorCode::getCode));
        Schema<Object> codeEnum = new ObjectSchema().addProperty("code",
                new StringSchema()._enum(group.stream().map(ErrorCode::getCode).toList()));
        Schema<Object> schema = new Schema<>().allOf(List.of(new Schema<>().$ref("#/components/schemas/Problem"), codeEnum));
        MediaType media = new MediaType().schema(schema);
        group.forEach(c -> media.addExamples(c.getCode(), new Example().summary(c.getTitle()).value(Map.of(
                "type", ProblemAdvice.TYPE_BASE_URI + c.getCode(), "title", c.getTitle(), "status", c.getStatus(),
                "code", c.getCode()))));
        return new ApiResponse().description(HttpStatus.valueOf(status).getReasonPhrase())
                .content(new Content().addMediaType(PROBLEM, media));
    }

    @Override
    public void customise(OpenAPI openApi) {
        if (openApi.getComponents() == null) {
            openApi.setComponents(new Components());
        }
        openApi.getComponents().addSchemas("Problem", buildProblemSchema());
        List<Map<String, Object>> catalog = Arrays.stream(ErrorCode.values())
                .sorted(Comparator.comparing(ErrorCode::getCode))
                .map(c -> {
                    Map<String, Object> entry = new LinkedHashMap<>();
                    entry.put("code", c.getCode());
                    entry.put("name", c.name().toLowerCase());
                    entry.put("status", c.getStatus());
                    entry.put("title", c.getTitle());
                    return entry;
                })
                .toList();
        openApi.addExtension(CATALOG_EXTENSION, catalog);
    }

    private Schema<Object> buildProblemSchema() {
        Schema<Object> field = new ObjectSchema()
                .addProperty("field", new StringSchema())
                .addProperty("code", new StringSchema())
                .addProperty("message", new StringSchema());
        Schema<Object> problem = new ObjectSchema()
                .addProperty("type", new StringSchema().description("URI of the error, https://kumi.dev/errors/<code>"))
                .addProperty("title", new StringSchema().description("Title of the catalog code; never decide by it"))
                .addProperty("status", new IntegerSchema().description("HTTP status"))
                .addProperty("code", new StringSchema().description("Catalog code: decide by it"))
                .addProperty("detail", new StringSchema().description("What happened in this request"))
                .addProperty("instance", new StringSchema().description("Path of the request"))
                .addProperty("errors", new ArraySchema().items(field).description("Fields that failed validation"));
        problem.setRequired(List.of("type", "title", "status", "code"));
        problem.setDescription("RFC 9457 problem with the Kumi catalog code");
        return problem;
    }
}
