package ${package}.exception;

import tech.kumi.contracts.kumi.errors.ErrorCode;
import tech.kumi.core.error.KumiException;

public class NoteNotFoundException extends KumiException {

    public NoteNotFoundException(String noteId) {
        super(ErrorCode.NOT_FOUND, "note " + noteId + " not found");
    }
}
