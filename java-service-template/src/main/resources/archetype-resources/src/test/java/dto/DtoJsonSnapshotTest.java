package ${package}.dto;

import java.time.Instant;
import java.util.List;
import org.junit.jupiter.api.Test;
import tech.kumi.core.page.PageInfoDTO;
import ${package}.dto.note.CreateNoteRequestDTO;
import ${package}.dto.note.NoteListResponseDTO;
import ${package}.dto.note.NoteResponseDTO;
import tech.kumi.testkit.json.JsonSnapshot;

class DtoJsonSnapshotTest {

    private final JsonSnapshot snapshot = new JsonSnapshot();

    @Test
    void noteDtosKeepTheirWireForm() {
        snapshot.assertRoundTrip(
                "create-note-request",
                CreateNoteRequestDTO.builder().text("hello").build(),
                CreateNoteRequestDTO.class);
        NoteResponseDTO note = NoteResponseDTO.builder()
                .id("01990000-0000-7000-8000-0000000000f1")
                .text("hello")
                .createdAt(Instant.parse("2026-12-14T12:00:00.123456Z"))
                .build();
        snapshot.assertSerialized("note-response", note);
        snapshot.assertSerialized(
                "note-list-response",
                NoteListResponseDTO.builder()
                        .data(List.of(note))
                        .page(PageInfoDTO.builder().hasMore(false).build())
                        .build());
    }
}
