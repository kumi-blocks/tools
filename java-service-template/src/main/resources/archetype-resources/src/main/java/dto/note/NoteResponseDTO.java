package ${package}.dto.note;

import com.fasterxml.jackson.annotation.JsonProperty;
import java.time.Instant;
import lombok.Builder;

@Builder
public record NoteResponseDTO(
        @JsonProperty("id") String id,
        @JsonProperty("text") String text,
        @JsonProperty("created_at") Instant createdAt) {}
