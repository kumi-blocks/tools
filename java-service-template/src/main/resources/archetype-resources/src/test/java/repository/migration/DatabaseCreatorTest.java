package ${package}.repository.migration;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.ResultSet;
import java.sql.SQLException;
import org.junit.jupiter.api.Test;
import org.testcontainers.postgresql.PostgreSQLContainer;
import tech.kumi.testkit.container.PostgresTestContainer;

class DatabaseCreatorTest {

    @Test
    void createsTheDatabaseOnceAndThenLeavesItAlone() throws SQLException {
        PostgreSQLContainer postgres = PostgresTestContainer.startContainer();
        String url = postgres.getJdbcUrl().replaceFirst("/[^/?]+(\\?|$)", "/${block}_creator_test$1");
        DatabaseCreator creator = new DatabaseCreator(url, postgres.getUsername(), postgres.getPassword());

        assertThat(creator.createIfMissing()).isTrue();
        assertThat(creator.createIfMissing()).isFalse();
        try (Connection connection = DriverManager.getConnection(url, postgres.getUsername(), postgres.getPassword());
                ResultSet rows = connection.createStatement().executeQuery("SELECT current_database()")) {
            rows.next();
            assertThat(rows.getString(1)).isEqualTo("${block}_creator_test");
        }
    }

    @Test
    void refusesAUrlWithoutADatabaseToCreate() {
        assertThatThrownBy(
                        () -> new DatabaseCreator("jdbc:postgresql://host:5432/postgres", "u", "p").createIfMissing())
                .hasMessageContaining("DATABASE_JDBC_URL");
        assertThatThrownBy(() -> new DatabaseCreator("jdbc:mysql://host/db", "u", "p").createIfMissing())
                .hasMessageContaining("DATABASE_JDBC_URL");
    }
}
