package ${package}.usecase.note;

import ${package}.dto.note.CreateNoteRequestDTO;
import ${package}.dto.note.NoteResponseDTO;
import tech.kumi.store.entity.IdempotentResult;

public interface ICreateNoteUseCase {

    IdempotentResult<NoteResponseDTO> execute(String idempotencyKey, CreateNoteRequestDTO request);
}
