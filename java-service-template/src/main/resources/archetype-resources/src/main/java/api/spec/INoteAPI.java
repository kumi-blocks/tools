package ${package}.api.spec;

import jakarta.validation.Valid;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import ${package}.dto.note.CreateNoteRequestDTO;
import ${package}.dto.note.NoteListResponseDTO;
import ${package}.dto.note.NoteResponseDTO;

@RequestMapping("/v1/notes")
public interface INoteAPI {

    @PostMapping
    ResponseEntity<NoteResponseDTO> createNote(
            @RequestHeader(value = "Idempotency-Key", required = false) String idempotencyKey,
            @Valid @RequestBody CreateNoteRequestDTO request);

    @GetMapping("/{note_id}")
    ResponseEntity<NoteResponseDTO> readNote(@PathVariable("note_id") String noteId);

    @GetMapping
    ResponseEntity<NoteListResponseDTO> listNotes(
            @RequestParam(value = "limit", required = false) String limit,
            @RequestParam(value = "cursor", required = false) String cursor);
}
