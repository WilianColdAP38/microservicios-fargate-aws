package ec.uide.auth;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.autoconfigure.jdbc.DataSourceAutoConfiguration;

// Excluyo la configuración automática del DataSource: SqliteRepositorio crea su propia
// conexión solo en modo local, y en AWS (DynamoDB) no necesito ninguna base SQL.
@SpringBootApplication(exclude = DataSourceAutoConfiguration.class)
public class AuthApplication {

    public static void main(String[] args) {
        SpringApplication.run(AuthApplication.class, args);
    }
}
