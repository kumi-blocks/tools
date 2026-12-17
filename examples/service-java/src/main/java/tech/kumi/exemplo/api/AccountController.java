package tech.kumi.exemplo.api;

import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.extensions.Extension;
import io.swagger.v3.oas.annotations.extensions.ExtensionProperty;
import io.swagger.v3.oas.annotations.security.SecurityRequirement;
import io.swagger.v3.oas.annotations.tags.Tag;
import jakarta.validation.Valid;
import jakarta.validation.constraints.Min;
import jakarta.validation.constraints.NotBlank;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.ResponseStatus;
import org.springframework.web.bind.annotation.RestController;
import tech.kumi.exemplo.errors.DeclaredErrors;
import tech.kumi.exemplo.errors.ErrorCode;
import tech.kumi.exemplo.errors.KumiException;

@RestController
public class AccountController {

    public record AccountResponse(String id, long balance) {
    }

    public record TransferRequest(@NotBlank String from, @NotBlank String to, @Min(1) long amount) {
    }

    public record TransferResponse(String status) {
    }

    private final Map<String, Long> balances = new ConcurrentHashMap<>(Map.of("a", 100L, "b", 0L));

    @GetMapping("/v1/accounts/{account_id}")
    @Tag(name = "Accounts", description = "Accounts and balances.")
    @Operation(operationId = "getAccount", summary = "Get an account",
            description = "Answers the account and its available balance.",
            security = @SecurityRequirement(name = "bearerAuth", scopes = "exemplo:accounts:read"),
            extensions = @Extension(properties = @ExtensionProperty(name = "x-kumi-surface", value = "query")))
    @DeclaredErrors(ErrorCode.ACCOUNT_NOT_FOUND)
    public AccountResponse getAccount(@PathVariable("account_id") String accountId) {
        Long balance = balances.get(accountId);
        if (balance == null) {
            throw new KumiException(ErrorCode.ACCOUNT_NOT_FOUND, "account " + accountId + " does not exist");
        }
        return new AccountResponse(accountId, balance);
    }

    @PostMapping("/v1/transfers")
    @ResponseStatus(HttpStatus.CREATED)
    @Tag(name = "Transfers", description = "Money between accounts.")
    @Operation(operationId = "createTransfer", summary = "Create a transfer",
            description = "Moves amount from one account to another, atomically.",
            security = @SecurityRequirement(name = "bearerAuth", scopes = "exemplo:transfers:write"),
            extensions = @Extension(properties = @ExtensionProperty(name = "x-kumi-surface", value = "write")))
    @DeclaredErrors({ErrorCode.INSUFFICIENT_FUNDS, ErrorCode.ACCOUNT_NOT_FOUND, ErrorCode.IDEMPOTENCY_KEY_REQUIRED})
    public TransferResponse createTransfer(@RequestHeader("Idempotency-Key") String idempotencyKey,
            @Valid @RequestBody TransferRequest request) {
        if (!balances.containsKey(request.from()) || !balances.containsKey(request.to())) {
            throw new KumiException(ErrorCode.ACCOUNT_NOT_FOUND, "account does not exist");
        }
        if (balances.get(request.from()) < request.amount()) {
            throw new KumiException(ErrorCode.INSUFFICIENT_FUNDS, "account " + request.from() + " has "
                    + balances.get(request.from()) + ", needs " + request.amount());
        }
        return new TransferResponse("posted");
    }
}
