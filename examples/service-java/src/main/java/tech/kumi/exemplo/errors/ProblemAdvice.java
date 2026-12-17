package tech.kumi.exemplo.errors;

import jakarta.servlet.http.HttpServletRequest;
import java.net.URI;
import java.util.List;
import java.util.Map;
import org.springframework.http.HttpStatus;
import org.springframework.http.MediaType;
import org.springframework.http.ProblemDetail;
import org.springframework.http.ResponseEntity;
import org.springframework.http.converter.HttpMessageNotReadableException;
import org.springframework.web.bind.MethodArgumentNotValidException;
import org.springframework.web.bind.MissingRequestHeaderException;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.RestControllerAdvice;
import org.springframework.web.servlet.resource.NoResourceFoundException;

/** Every error leaves as an RFC 9457 problem with the catalog code in "code". */
@RestControllerAdvice
public class ProblemAdvice {

    public static final String TYPE_BASE_URI = "https://kumi.dev/errors/";

    @ExceptionHandler(KumiException.class)
    public ResponseEntity<ProblemDetail> handleKumi(KumiException e, HttpServletRequest request) {
        return buildResponse(e.getErrorCode(), e.getMessage(), request, List.of());
    }

    @ExceptionHandler(MethodArgumentNotValidException.class)
    public ResponseEntity<ProblemDetail> handleInvalid(MethodArgumentNotValidException e, HttpServletRequest request) {
        List<Map<String, String>> fields = e.getBindingResult().getFieldErrors().stream()
                .map(f -> Map.of("field", "body." + f.getField(), "code", "KUMI-0010",
                        "message", String.valueOf(f.getDefaultMessage())))
                .toList();
        return buildResponse(ErrorCode.VALIDATION_FAILED, "validation failed", request, fields);
    }

    @ExceptionHandler(HttpMessageNotReadableException.class)
    public ResponseEntity<ProblemDetail> handleUnreadable(HttpMessageNotReadableException e, HttpServletRequest request) {
        return buildResponse(ErrorCode.VALIDATION_FAILED, "the body is not valid JSON for this operation", request, List.of());
    }

    @ExceptionHandler(MissingRequestHeaderException.class)
    public ResponseEntity<ProblemDetail> handleMissingHeader(MissingRequestHeaderException e, HttpServletRequest request) {
        ErrorCode code = "Idempotency-Key".equalsIgnoreCase(e.getHeaderName())
                ? ErrorCode.IDEMPOTENCY_KEY_REQUIRED : ErrorCode.VALIDATION_FAILED;
        return buildResponse(code, e.getHeaderName() + " header is required", request, List.of());
    }

    @ExceptionHandler(NoResourceFoundException.class)
    public ResponseEntity<Void> handleNoRoute() {
        return ResponseEntity.notFound().build();
    }

    @ExceptionHandler(Exception.class)
    public ResponseEntity<ProblemDetail> handleUnexpected(Exception e, HttpServletRequest request) {
        return buildResponse(ErrorCode.INTERNAL, null, request, List.of());
    }

    private ResponseEntity<ProblemDetail> buildResponse(ErrorCode code, String detail, HttpServletRequest request,
            List<Map<String, String>> fields) {
        ProblemDetail problem = ProblemDetail.forStatusAndDetail(HttpStatus.valueOf(code.getStatus()), detail);
        problem.setType(URI.create(TYPE_BASE_URI + code.getCode()));
        problem.setTitle(code.getTitle());
        problem.setInstance(URI.create(request.getRequestURI()));
        problem.setProperty("code", code.getCode());
        if (!fields.isEmpty()) {
            problem.setProperty("errors", fields);
        }
        return ResponseEntity.status(code.getStatus()).contentType(MediaType.APPLICATION_PROBLEM_JSON).body(problem);
    }
}
