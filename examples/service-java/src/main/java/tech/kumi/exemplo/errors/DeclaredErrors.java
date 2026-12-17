package tech.kumi.exemplo.errors;

import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;

/** The catalog errors a handler can return besides {@link ErrorCode#CHAIN}; ErrorDocsCustomizer documents them. */
@Target(ElementType.METHOD)
@Retention(RetentionPolicy.RUNTIME)
public @interface DeclaredErrors {
    ErrorCode[] value();
}
