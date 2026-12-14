package ${package}.config;

import static org.assertj.core.api.Assertions.assertThat;

import java.util.HashMap;
import java.util.Map;
import org.junit.jupiter.api.Test;
import org.springframework.boot.WebApplicationType;
import org.springframework.boot.builder.SpringApplicationBuilder;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.env.ConfigurableEnvironment;
import org.springframework.core.env.MapPropertySource;
import org.springframework.core.env.StandardEnvironment;

class ProfileConfigTest {

    @Test
    void localProfileTargetsTheDevEnvironmentWithAnOwnDatabase() {
        ConfigurableEnvironment environment =
                loadEnvironment(Map.of("KUMI_ENV", "local", "KUMI_DEV_HOST", "devbox", "KUMI_DEV_USER", "ana"));

        assertThat(environment.getActiveProfiles()).containsExactly("local");
        assertThat(environment.getProperty("spring.datasource.url"))
                .isEqualTo("jdbc:postgresql://devbox:5432/${block}_ana");
        assertThat(environment.getProperty("KAFKA_BROKERS")).isEqualTo("devbox:19092");
    }

    @Test
    void devProfileUsesClusterAddressesAndEnvironmentWins() {
        ConfigurableEnvironment environment =
                loadEnvironment(Map.of("KUMI_ENV", "dev", "KAFKA_BROKERS", "override:9092"));

        assertThat(environment.getActiveProfiles()).containsExactly("dev");
        assertThat(environment.getProperty("KAFKA_BROKERS")).isEqualTo("override:9092");
        assertThat(environment.getProperty("spring.datasource.url"))
                .isEqualTo("jdbc:postgresql://kumi-pg-rw.kumi-infra.svc.cluster.local:5432/${block}");
    }

    private static ConfigurableEnvironment loadEnvironment(Map<String, Object> variables) {
        StandardEnvironment environment = new StandardEnvironment();
        Map<String, Object> overrides = new HashMap<>(variables);
        overrides.putIfAbsent("KUMI_ENV", "");
        environment.getPropertySources().addFirst(new MapPropertySource("test-env", overrides));
        try (ConfigurableApplicationContext context = new SpringApplicationBuilder(EmptyConfiguration.class)
                .web(WebApplicationType.NONE)
                .environment(environment)
                .logStartupInfo(false)
                .run()) {
            return context.getEnvironment();
        }
    }

    @Configuration(proxyBeanMethods = false)
    static class EmptyConfiguration {}
}
