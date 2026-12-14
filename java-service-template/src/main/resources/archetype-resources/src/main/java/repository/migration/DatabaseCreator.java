package ${package}.repository.migration;

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Statement;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;

@Slf4j
@RequiredArgsConstructor
public class DatabaseCreator {

    private static final Pattern JDBC_URL = Pattern.compile("^(jdbc:postgresql://[^/]+/)([^?]+)(\\?.*)?$");
    private static final String MAINTENANCE_DATABASE = "postgres";

    private final String jdbcUrl;
    private final String user;
    private final String password;

    public boolean createIfMissing() {
        Matcher matcher = matchUrl();
        String database = matcher.group(2);
        String maintenanceUrl =
                matcher.group(1) + MAINTENANCE_DATABASE + (matcher.group(3) == null ? "" : matcher.group(3));
        try (Connection connection = DriverManager.getConnection(maintenanceUrl, user, password)) {
            if (existsDatabase(connection, database)) {
                return false;
            }
            try (Statement statement = connection.createStatement()) {
                statement.execute("CREATE DATABASE " + quoteIdentifier(database));
            }
            log.info("[c=DatabaseCreator][m=createIfMissing] Database created - database={}", database);
            return true;
        } catch (SQLException e) {
            throw new IllegalStateException("could not create database " + database, e);
        }
    }

    private Matcher matchUrl() {
        Matcher matcher = JDBC_URL.matcher(jdbcUrl);
        if (!matcher.matches() || matcher.group(2).equals(MAINTENANCE_DATABASE)) {
            throw new IllegalStateException(
                    "DATABASE_JDBC_URL must be jdbc:postgresql://<host>/<database> naming the database to create");
        }
        return matcher;
    }

    private static boolean existsDatabase(Connection connection, String database) throws SQLException {
        try (PreparedStatement query = connection.prepareStatement("SELECT 1 FROM pg_database WHERE datname = ?")) {
            query.setString(1, database);
            try (ResultSet rows = query.executeQuery()) {
                return rows.next();
            }
        }
    }

    private static String quoteIdentifier(String identifier) {
        return "\"" + identifier.replace("\"", "\"\"") + "\"";
    }
}
