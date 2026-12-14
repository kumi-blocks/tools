package ${package}.dto.note;

import com.fasterxml.jackson.annotation.JsonProperty;
import java.util.List;
import lombok.Builder;
import tech.kumi.core.page.PageInfoDTO;

@Builder
public record NoteListResponseDTO(
        @JsonProperty("data") List<NoteResponseDTO> data,
        @JsonProperty("page") PageInfoDTO page) {}
