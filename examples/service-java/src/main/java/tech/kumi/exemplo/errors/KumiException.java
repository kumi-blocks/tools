package tech.kumi.exemplo.errors;

public class KumiException extends RuntimeException {

    private final ErrorCode errorCode;

    public KumiException(ErrorCode errorCode, String detail) {
        super(detail);
        this.errorCode = errorCode;
    }

    public ErrorCode getErrorCode() {
        return errorCode;
    }
}
