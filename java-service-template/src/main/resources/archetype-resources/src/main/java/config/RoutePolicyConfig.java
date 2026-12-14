package ${package}.config;

import java.util.Map;
import java.util.Set;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import tech.kumi.auth.service.RoutePolicy;

@Configuration
public class RoutePolicyConfig {

    public static final String SCOPE_NOTES_READ = "${block}:notes:read";
    public static final String SCOPE_NOTES_WRITE = "${block}:notes:write";

    @Bean
    public RoutePolicy routePolicy() {
        return new RoutePolicy(
                Map.of(
                        "POST /v1/notes", SCOPE_NOTES_WRITE,
                        "GET /v1/notes", SCOPE_NOTES_READ,
                        "GET /v1/notes/{note_id}", SCOPE_NOTES_READ),
                Set.of());
    }
}
