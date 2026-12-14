package ${package}.mapper;

import java.util.List;
import tech.kumi.core.page.Cursor;
import tech.kumi.core.page.Page;
import ${package}.dto.note.NoteListResponseDTO;
import ${package}.dto.note.NoteResponseDTO;
import ${package}.entity.Note;

public abstract class NoteMapper {

    private NoteMapper() {}

    public static NoteResponseDTO toResponseDTO(Note note) {
        return NoteResponseDTO.builder()
                .id(note.getId().toString())
                .text(note.getText())
                .createdAt(note.getCreatedAt())
                .build();
    }

    public static NoteListResponseDTO toListResponseDTO(Page<Note> page) {
        List<NoteResponseDTO> data =
                page.items().stream().map(NoteMapper::toResponseDTO).toList();
        return NoteListResponseDTO.builder().data(data).page(page.toInfo()).build();
    }

    public static Cursor toCursor(Note note) {
        return new Cursor("", note.getId());
    }
}
