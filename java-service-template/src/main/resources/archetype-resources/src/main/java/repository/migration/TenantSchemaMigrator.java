package ${package}.repository.migration;

import javax.sql.DataSource;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.flywaydb.core.Flyway;
import org.springframework.beans.factory.SmartInitializingSingleton;
import tech.kumi.tenancy.entity.Tenant;
import tech.kumi.tenancy.service.StaticTenantResolver;

@Slf4j
@RequiredArgsConstructor
public class TenantSchemaMigrator implements SmartInitializingSingleton {

    private final DataSource dataSource;
    private final StaticTenantResolver resolver;

    @Override
    public void afterSingletonsInstantiated() {
        for (Tenant tenant : resolver.listTenants()) {
            migrateSchema(tenant.schema());
        }
    }

    public void migrateSchema(String schema) {
        int applied = Flyway.configure()
                .dataSource(dataSource)
                .schemas(schema)
                .createSchemas(true)
                .locations("classpath:db/migration")
                .javaMigrations(
                        new StoreScriptMigration("1", "kumi store outbox", "kumi/store/outbox/schema.sql"),
                        new StoreScriptMigration("2", "kumi store idempotency", "kumi/store/idempotency/schema.sql"),
                        new StoreScriptMigration("3", "kumi events inbox", "kumi/events/inbox/schema.sql"))
                .load()
                .migrate()
                .migrationsExecuted;
        log.info("[c=TenantSchemaMigrator][m=migrateSchema] Schema migrated - schema={}, applied={}", schema, applied);
    }
}
