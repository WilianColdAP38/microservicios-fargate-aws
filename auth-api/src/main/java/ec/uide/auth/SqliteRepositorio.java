package ec.uide.auth;

import java.io.File;
import java.util.List;
import java.util.Map;

import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.datasource.DriverManagerDataSource;
import org.springframework.stereotype.Repository;

// Se activa cuando DB_ENGINE=sqlite o cuando la variable no existe (entorno local)
@Repository
@ConditionalOnProperty(name = "app.db-engine", havingValue = "sqlite", matchIfMissing = true)
public class SqliteRepositorio implements AuthRepositorio {

    private final JdbcTemplate jdbc;

    public SqliteRepositorio() {
        // SQLite crea el archivo .db, pero no la carpeta, así que la creo antes de conectar
        new File("data").mkdirs();
        DriverManagerDataSource ds = new DriverManagerDataSource("jdbc:sqlite:data/auth.db");
        // Cargo el driver por nombre para que funcione dentro del .jar de Spring Boot
        ds.setDriverClassName("org.sqlite.JDBC");
        this.jdbc = new JdbcTemplate(ds);
        crearTablas();
        System.out.println("[auth-api] Usando SQLite en data/auth.db");
    }

    private void crearTablas() {
        jdbc.execute("""
            CREATE TABLE IF NOT EXISTS credenciales (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                correo TEXT NOT NULL UNIQUE,
                password_hash TEXT NOT NULL
            )""");
        // Aquí guardo cada intento de login, válido o no. Es lo que uso para
        // demostrar que la base persiste después de reiniciar el contenedor.
        jdbc.execute("""
            CREATE TABLE IF NOT EXISTS intentos_login (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                correo TEXT NOT NULL,
                exitoso INTEGER NOT NULL,
                fecha TEXT DEFAULT CURRENT_TIMESTAMP
            )""");
    }

    @Override
    public String motor() {
        return "sqlite";
    }

    @Override
    public boolean registrar(String correo, String passwordHash) {
        // Reviso antes de insertar porque Spring no traduce bien el error UNIQUE de SQLite
        Integer existe = jdbc.queryForObject("SELECT COUNT(*) FROM credenciales WHERE correo = ?", Integer.class, correo);
        if (existe != null && existe > 0) {
            return false;
        }
        jdbc.update("INSERT INTO credenciales (correo, password_hash) VALUES (?, ?)", correo, passwordHash);
        return true;
    }

    @Override
    public boolean credencialValida(String correo, String passwordHash) {
        Integer coincidencias = jdbc.queryForObject(
                "SELECT COUNT(*) FROM credenciales WHERE correo = ? AND password_hash = ?",
                Integer.class, correo, passwordHash);
        return coincidencias != null && coincidencias > 0;
    }

    @Override
    public void registrarIntento(String correo, boolean exitoso) {
        jdbc.update("INSERT INTO intentos_login (correo, exitoso) VALUES (?, ?)", correo, exitoso ? 1 : 0);
    }

    @Override
    public List<Map<String, Object>> intentos() {
        return jdbc.queryForList("SELECT * FROM intentos_login ORDER BY id DESC");
    }
}
