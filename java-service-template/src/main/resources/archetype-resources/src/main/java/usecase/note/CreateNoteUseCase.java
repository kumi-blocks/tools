package ${package}.usecase.note;

import java.nio.charset.StandardCharsets;
import java.time.Clock;
import java.time.temporal.ChronoUnit;
import java.util.Map;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Service;
import tech.kumi.core.id.UuidV7Generator;
import ${package}.dto.note.CreateNoteRequestDTO;
import ${package}.dto.note.NoteResponseDTO;
import ${package}.entity.Note;
import ${package}.mapper.NoteMapper;
import ${package}.repository.NoteRepository;
import tech.kumi.store.entity.IdempotencyKey;
import tech.kumi.store.entity.IdempotentResult;
import tech.kumi.store.entity.OutboxMessage;
import tech.kumi.store.repository.OutboxRepository;
import tech.kumi.store.service.IdempotencyService;
import tech.kumi.tenancy.context.TenantContext;

@Slf4j
@Service
@RequiredArgsConstructor
public class CreateNoteUseCase implements ICreateNoteUseCase {

    public static final String OPERATION = "POST /v1/notes";
    public static final String HASH_VERSION = "notes.create.v1";
    public static final String TOPIC = "${block}.note.v1";
    public static final String EVENT_TYPE = "${block}.note.created";

    private final NoteRepository noteRepository;
    private final OutboxRepository outboxRepository;
    private final IdempotencyService idempotencyService;
    private final UuidV7Generator uuidGenerator;
    private final Clock clock;

    @Override
    public IdempotentResult<NoteResponseDTO> execute(String idempotencyKey, CreateNoteRequestDTO request) {
        IdempotencyKey key = idempotencyService.buildKey(OPERATION, HASH_VERSION, idempotencyKey, request);
        return idempotencyService.callIdempotent(key, 201, NoteResponseDTO.class, () -> createNote(request));
    }

    private NoteResponseDTO createNote(CreateNoteRequestDTO request) {
        Note note = Note.builder()
                .id(uuidGenerator.generate())
                .tenantId(TenantContext.requireTenant().id())
                .text(request.text())
                .createdAt(clock.instant().truncatedTo(ChronoUnit.MICROS))
                .build();
        noteRepository.insertNote(note);
        outboxRepository.writeMessages(buildEvent(note));
        log.info("[c=CreateNoteUseCase][m=createNote] Note created - noteId={}", note.getId());
        return NoteMapper.toResponseDTO(note);
    }

    private static OutboxMessage buildEvent(Note note) {
        String payload = "{\"id\":\"" + note.getId() + "\"}";
        return OutboxMessage.builder()
                .tenantId(note.getTenantId())
                .aggregateType("note")
                .aggregateId(note.getId().toString())
                .aggregateVersion(1)
                .eventType(EVENT_TYPE)
                .topic(TOPIC)
                .headers(Map.of())
                .payload(payload.getBytes(StandardCharsets.UTF_8))
                .build();
    }
}
