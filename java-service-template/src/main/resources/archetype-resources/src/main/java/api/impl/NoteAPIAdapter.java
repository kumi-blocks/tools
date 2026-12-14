package ${package}.api.impl;

import lombok.RequiredArgsConstructor;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.RestController;
import ${package}.api.spec.INoteAPI;
import ${package}.dto.note.CreateNoteRequestDTO;
import ${package}.dto.note.NoteListResponseDTO;
import ${package}.dto.note.NoteResponseDTO;
import ${package}.usecase.note.ICreateNoteUseCase;
import ${package}.usecase.note.IListNotesUseCase;
import ${package}.usecase.note.IReadNoteUseCase;
import tech.kumi.store.entity.IdempotentResult;

@RestController
@RequiredArgsConstructor
public class NoteAPIAdapter implements INoteAPI {

    private final ICreateNoteUseCase createNoteUseCase;
    private final IReadNoteUseCase readNoteUseCase;
    private final IListNotesUseCase listNotesUseCase;

    @Override
    public ResponseEntity<NoteResponseDTO> createNote(String idempotencyKey, CreateNoteRequestDTO request) {
        IdempotentResult<NoteResponseDTO> result = createNoteUseCase.execute(idempotencyKey, request);
        ResponseEntity.BodyBuilder response = ResponseEntity.status(HttpStatus.CREATED);
        if (result.replayed()) {
            response.header(IdempotentResult.REPLAYED_HEADER, "true");
        }
        return response.body(result.readValue());
    }

    @Override
    public ResponseEntity<NoteResponseDTO> readNote(String noteId) {
        return ResponseEntity.ok(readNoteUseCase.execute(noteId));
    }

    @Override
    public ResponseEntity<NoteListResponseDTO> listNotes(String limit, String cursor) {
        return ResponseEntity.ok(listNotesUseCase.execute(limit, cursor));
    }
}
