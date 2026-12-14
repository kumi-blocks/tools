package ${package}.dto.note;

import com.fasterxml.jackson.annotation.JsonProperty;
import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;
import lombok.Builder;

@Builder
public record CreateNoteRequestDTO(
        @JsonProperty("text") @NotBlank @Size(max = 1000) String text) {}
