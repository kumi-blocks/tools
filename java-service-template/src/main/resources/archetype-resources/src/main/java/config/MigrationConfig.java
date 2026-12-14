package ${package}.config;

import javax.sql.DataSource;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import ${package}.repository.migration.TenantSchemaMigrator;
import tech.kumi.tenancy.service.StaticTenantResolver;

@Configuration
public class MigrationConfig {

    @Bean
    @ConditionalOnProperty(name = "MIGRATE_ON_START", havingValue = "true")
    public TenantSchemaMigrator tenantSchemaMigrator(DataSource dataSource, StaticTenantResolver resolver) {
        return new TenantSchemaMigrator(dataSource, resolver);
    }
}
