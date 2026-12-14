package ${package}.usecase.note;

import ${package}.dto.note.NoteResponseDTO;

public interface IReadNoteUseCase {

    NoteResponseDTO execute(String noteId);
}
