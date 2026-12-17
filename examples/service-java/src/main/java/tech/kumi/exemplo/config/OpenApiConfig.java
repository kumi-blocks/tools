package tech.kumi.exemplo.config;

import io.swagger.v3.oas.models.Components;
import io.swagger.v3.oas.models.OpenAPI;
import io.swagger.v3.oas.models.info.Contact;
import io.swagger.v3.oas.models.info.Info;
import io.swagger.v3.oas.models.info.License;
import io.swagger.v3.oas.models.security.SecurityScheme;
import io.swagger.v3.oas.models.servers.Server;
import java.util.List;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
public class OpenApiConfig {

    @Bean
    public OpenAPI openApi() {
        return new OpenAPI()
                .info(new Info().title("Kumi Exemplo API").version("1.0.0")
                        .description("Example of a Kumi Java service written code-first with springdoc.")
                        .license(new License().name("Proprietary").identifier("LicenseRef-Proprietary"))
                        .contact(new Contact().name("Kumi").url("https://kumi.dev")))
                .servers(List.of(new Server().url("https://api.kumi.dev/exemplo").description("Edge")))
                .components(new Components().addSecuritySchemes("bearerAuth",
                        new SecurityScheme().type(SecurityScheme.Type.HTTP).scheme("bearer").bearerFormat("JWT")));
    }
}
