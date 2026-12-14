package ${package}.config;

import javax.sql.DataSource;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.env.Environment;
import ${package}.repository.migration.DatabaseCreator;
import ${package}.repository.migration.TenantSchemaMigrator;
import tech.kumi.tenancy.service.StaticTenantResolver;

@Configuration
public class MigrationConfig {

    @Bean
    @ConditionalOnProperty(name = "MIGRATE_ON_START", havingValue = "true")
    public TenantSchemaMigrator tenantSchemaMigrator(
            DataSource dataSource, StaticTenantResolver resolver, Environment environment) {
        if (environment.getProperty("DATABASE_CREATE_IF_MISSING", Boolean.class, false)) {
            new DatabaseCreator(
                            environment.getRequiredProperty("spring.datasource.url"),
                            environment.getRequiredProperty("spring.datasource.username"),
                            environment.getRequiredProperty("spring.datasource.password"))
                    .createIfMissing();
        }
        return new TenantSchemaMigrator(dataSource, resolver);
    }
}
