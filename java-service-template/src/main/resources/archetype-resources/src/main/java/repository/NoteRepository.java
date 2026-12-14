package ${package}.repository;

import java.sql.Timestamp;
import java.util.List;
import java.util.Optional;
import java.util.UUID;
import lombok.RequiredArgsConstructor;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Repository;
import tech.kumi.core.page.PageRequest;
import ${package}.entity.Note;

@Repository
@RequiredArgsConstructor
public class NoteRepository {

    private static final RowMapper<Note> ROW_MAPPER = (row, index) -> Note.builder()
            .id(row.getObject("id", UUID.class))
            .tenantId(row.getObject("tenant_id", UUID.class))
            .text(row.getString("text"))
            .createdAt(row.getTimestamp("created_at").toInstant())
            .build();

    private final JdbcTemplate jdbcTemplate;

    public void insertNote(Note note) {
        jdbcTemplate.update(
                "INSERT INTO notes (id, tenant_id, text, created_at) VALUES (?, ?, ?, ?)",
                note.getId(),
                note.getTenantId(),
                note.getText(),
                Timestamp.from(note.getCreatedAt()));
    }

    public Optional<Note> findNote(UUID id) {
        return jdbcTemplate
                .query("SELECT id, tenant_id, text, created_at FROM notes WHERE id = ?", ROW_MAPPER, id)
                .stream()
                .findFirst();
    }

    public List<Note> listNotes(PageRequest request) {
        if (request.after() == null) {
            return jdbcTemplate.query(
                    "SELECT id, tenant_id, text, created_at FROM notes ORDER BY id LIMIT ?",
                    ROW_MAPPER,
                    request.fetchLimit());
        }
        return jdbcTemplate.query(
                "SELECT id, tenant_id, text, created_at FROM notes WHERE id > ? ORDER BY id LIMIT ?",
                ROW_MAPPER,
                request.after().id(),
                request.fetchLimit());
    }
}
