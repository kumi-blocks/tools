package ${package}.usecase.note;

import java.util.UUID;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import tech.kumi.core.id.UuidParser;
import ${package}.dto.note.NoteResponseDTO;
import ${package}.exception.NoteNotFoundException;
import ${package}.mapper.NoteMapper;
import ${package}.repository.NoteRepository;
import tech.kumi.store.entity.TransactionOptions;
import tech.kumi.store.service.TenantTransactionService;

@Service
@RequiredArgsConstructor
public class ReadNoteUseCase implements IReadNoteUseCase {

    private static final TransactionOptions READ_ONLY = new TransactionOptions(
            TransactionOptions.defaults().isolation(), true, TransactionOptions.DEFAULT_MAX_ATTEMPTS);

    private final NoteRepository noteRepository;
    private final TenantTransactionService transactionService;

    @Override
    public NoteResponseDTO execute(String noteId) {
        UUID id = UuidParser.parse(noteId).orElseThrow(() -> new NoteNotFoundException(noteId));
        return transactionService.callInTransaction(
                READ_ONLY,
                () -> noteRepository
                        .findNote(id)
                        .map(NoteMapper::toResponseDTO)
                        .orElseThrow(() -> new NoteNotFoundException(noteId)));
    }
}
