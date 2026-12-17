package tech.kumi.exemplo.errors;

import java.util.List;

/**
 * The error catalog of the service: the platform codes of kumi-core (KUMI-*) it can answer plus its own. The source
 * of the problem bodies, of the OpenAPI responses and of the docs catalog.
 */
public enum ErrorCode {
    VALIDATION_FAILED("KUMI-0001", 400, "Validation failed"),
    UNAUTHENTICATED("KUMI-0002", 401, "Unauthenticated"),
    INSUFFICIENT_SCOPE("KUMI-0004", 403, "Insufficient scope"),
    IDEMPOTENCY_KEY_REQUIRED("KUMI-0007", 400, "Idempotency-Key header is required"),
    QUOTA_EXCEEDED("KUMI-0012", 429, "Quota exceeded"),
    TENANT_NOT_RESOLVED("KUMI-0013", 401, "Tenant not resolved"),
    INTERNAL("KUMI-0014", 500, "Internal error"),
    UNAVAILABLE("KUMI-0015", 503, "Service unavailable"),
    INSUFFICIENT_FUNDS("EXEMPLO-0001", 422, "Insufficient funds"),
    ACCOUNT_NOT_FOUND("EXEMPLO-0002", 404, "Account not found");

    /** What the auth chain and the runtime can answer on any route; documented on every operation. */
    public static final List<ErrorCode> CHAIN = List.of(
            VALIDATION_FAILED, UNAUTHENTICATED, TENANT_NOT_RESOLVED, INSUFFICIENT_SCOPE, QUOTA_EXCEEDED, INTERNAL,
            UNAVAILABLE);

    private final String code;
    private final int status;
    private final String title;

    ErrorCode(String code, int status, String title) {
        this.code = code;
        this.status = status;
        this.title = title;
    }

    public String getCode() {
        return code;
    }

    public int getStatus() {
        return status;
    }

    public String getTitle() {
        return title;
    }
}
