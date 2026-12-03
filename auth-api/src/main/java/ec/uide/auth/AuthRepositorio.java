package ec.uide.auth;

import java.util.List;
import java.util.Map;

// El controlador solo conoce esta interfaz. Spring crea SqliteRepositorio o
// DynamoRepositorio según el valor de DB_ENGINE (sqlite en local, dynamodb en AWS).
public interface AuthRepositorio {

    String motor();

    // Devuelve false si el correo ya estaba registrado
    boolean registrar(String correo, String passwordHash);

    boolean credencialValida(String correo, String passwordHash);

    void registrarIntento(String correo, boolean exitoso);

    List<Map<String, Object>> intentos();
}
