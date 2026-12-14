package ${package}.usecase.note;

import java.util.Map;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import tech.kumi.core.page.CursorPagination;
import tech.kumi.core.page.PageRequest;
import ${package}.dto.note.NoteListResponseDTO;
import ${package}.mapper.NoteMapper;
import ${package}.repository.NoteRepository;
import tech.kumi.store.entity.TransactionOptions;
import tech.kumi.store.service.TenantTransactionService;

@Service
@RequiredArgsConstructor
public class ListNotesUseCase implements IListNotesUseCase {

    private static final TransactionOptions READ_ONLY = new TransactionOptions(
            TransactionOptions.defaults().isolation(), true, TransactionOptions.DEFAULT_MAX_ATTEMPTS);

    private final NoteRepository noteRepository;
    private final TenantTransactionService transactionService;

    @Override
    public NoteListResponseDTO execute(String limit, String cursor) {
        PageRequest request = CursorPagination.parseRequest(limit, cursor, Map.of());
        return transactionService.callInTransaction(
                READ_ONLY,
                () -> NoteMapper.toListResponseDTO(
                        CursorPagination.buildPage(noteRepository.listNotes(request), request, NoteMapper::toCursor)));
    }
}
