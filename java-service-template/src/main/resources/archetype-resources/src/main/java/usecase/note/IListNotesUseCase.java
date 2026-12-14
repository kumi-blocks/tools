package ${package}.usecase.note;

import ${package}.dto.note.NoteListResponseDTO;

public interface IListNotesUseCase {

    NoteListResponseDTO execute(String limit, String cursor);
}
