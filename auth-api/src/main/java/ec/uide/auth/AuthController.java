package ec.uide.auth;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;

import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/auth")
public class AuthController {

    // Spring convierte el JSON {"correo": "...", "password": "..."} en este record
    record Credenciales(String correo, String password) {}

    private final AuthRepositorio repo;

    public AuthController(AuthRepositorio repo) {
        this.repo = repo;
        // Dejo un usuario de prueba para que el login funcione desde el primer arranque.
        // Si ya existe, registrar() devuelve false y no pasa nada.
        repo.registrar("admin@uide.edu.ec", hashear("admin123"));
    }

    private static String hashear(String password) {
        try {
            byte[] hash = MessageDigest.getInstance("SHA-256")
                    .digest(password.getBytes(StandardCharsets.UTF_8));
            return HexFormat.of().formatHex(hash);
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }

    private static boolean incompletas(Credenciales c) {
        return c == null || c.correo() == null || c.correo().isBlank()
                || c.password() == null || c.password().isBlank();
    }

    @GetMapping("/health")
    public Map<String, Object> health() {
        return Map.of("servicio", "auth-api", "estado", "ok", "base_datos", repo.motor());
    }

    @PostMapping("/registro")
    public ResponseEntity<Map<String, Object>> registro(@RequestBody Credenciales c) {
        if (incompletas(c)) {
            return ResponseEntity.badRequest().body(Map.of("error", "correo y password son obligatorios"));
        }
        if (!repo.registrar(c.correo(), hashear(c.password()))) {
            return ResponseEntity.status(HttpStatus.CONFLICT).body(Map.of("error", "Ese correo ya está registrado"));
        }
        return ResponseEntity.status(HttpStatus.CREATED).body(Map.of("mensaje", "Credenciales registradas", "correo", c.correo()));
    }

    @PostMapping("/login")
    public ResponseEntity<Map<String, Object>> login(@RequestBody Credenciales c) {
        if (incompletas(c)) {
            return ResponseEntity.badRequest().body(Map.of("error", "correo y password son obligatorios"));
        }
        // Comparo el hash de lo que llega con el hash guardado; la contraseña real nunca se almacena
        boolean valido = repo.credencialValida(c.correo(), hashear(c.password()));
        repo.registrarIntento(c.correo(), valido);

        if (valido) {
            return ResponseEntity.ok(Map.of("valido", true, "mensaje", "Credenciales válidas"));
        }
        return ResponseEntity.status(HttpStatus.UNAUTHORIZED)
                .body(Map.of("valido", false, "mensaje", "Credenciales inválidas"));
    }

    @GetMapping("/intentos")
    public List<Map<String, Object>> intentos() {
        return repo.intentos();
    }
}
