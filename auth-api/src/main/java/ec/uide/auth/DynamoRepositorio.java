package ec.uide.auth;

import java.time.ZoneOffset;
import java.time.ZonedDateTime;
import java.time.format.DateTimeFormatter;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Repository;

import software.amazon.awssdk.services.dynamodb.DynamoDbClient;
import software.amazon.awssdk.services.dynamodb.model.AttributeValue;
import software.amazon.awssdk.services.dynamodb.model.ConditionalCheckFailedException;
import software.amazon.awssdk.services.dynamodb.model.ReturnValue;
import software.amazon.awssdk.services.dynamodb.model.ScanRequest;
import software.amazon.awssdk.services.dynamodb.model.ScanResponse;

// Se activa con DB_ENGINE=dynamodb (así está en la definición de tarea de ECS).
// Toda Auth API usa una sola tabla, auth_table, con la clave de partición "pk":
//   CRED#correo     -> credenciales (correo + hash)
//   INTENTO#n       -> cada intento de login
//   CONTADOR        -> último número de intento, para tener ids 1, 2, 3...
@Repository
@ConditionalOnProperty(name = "app.db-engine", havingValue = "dynamodb")
public class DynamoRepositorio implements AuthRepositorio {

    private static final DateTimeFormatter FECHA = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss");

    private final DynamoDbClient dynamo;
    private final String tabla;

    public DynamoRepositorio(@Value("${app.dynamodb-table}") String tabla) {
        // No paso credenciales: en Fargate el SDK las toma del rol IAM de la tarea, y la región de AWS_REGION
        this.dynamo = DynamoDbClient.create();
        this.tabla = tabla;
        System.out.println("[auth-api] Usando DynamoDB, tabla " + tabla);
    }

    private static AttributeValue s(String valor) {
        return AttributeValue.fromS(valor);
    }

    private static AttributeValue n(long valor) {
        return AttributeValue.fromN(Long.toString(valor));
    }

    @Override
    public String motor() {
        return "dynamodb";
    }

    @Override
    public boolean registrar(String correo, String passwordHash) {
        try {
            // La condición hace que DynamoDB rechace el put si ese correo ya existe
            dynamo.putItem(r -> r.tableName(tabla)
                    .item(Map.of("pk", s("CRED#" + correo), "correo", s(correo), "password_hash", s(passwordHash)))
                    .conditionExpression("attribute_not_exists(pk)"));
            return true;
        } catch (ConditionalCheckFailedException e) {
            return false;
        }
    }

    @Override
    public boolean credencialValida(String correo, String passwordHash) {
        Map<String, AttributeValue> item = dynamo.getItem(r -> r.tableName(tabla)
                .key(Map.of("pk", s("CRED#" + correo)))).item();
        return item != null && item.containsKey("password_hash")
                && item.get("password_hash").s().equals(passwordHash);
    }

    @Override
    public void registrarIntento(String correo, boolean exitoso) {
        long id = Long.parseLong(dynamo.updateItem(r -> r.tableName(tabla)
                .key(Map.of("pk", s("CONTADOR")))
                .updateExpression("ADD ultimo :uno")
                .expressionAttributeValues(Map.of(":uno", n(1)))
                .returnValues(ReturnValue.UPDATED_NEW))
                .attributes().get("ultimo").n());

        dynamo.putItem(r -> r.tableName(tabla).item(Map.of(
                "pk", s("INTENTO#" + id),
                "id", n(id),
                "correo", s(correo),
                "exitoso", n(exitoso ? 1 : 0),
                "fecha", s(ZonedDateTime.now(ZoneOffset.UTC).format(FECHA)))));
    }

    @Override
    public List<Map<String, Object>> intentos() {
        List<Map<String, Object>> lista = new ArrayList<>();
        Map<String, AttributeValue> inicio = null;
        do {
            ScanRequest.Builder pedido = ScanRequest.builder().tableName(tabla)
                    .filterExpression("begins_with(pk, :p)")
                    .expressionAttributeValues(Map.of(":p", s("INTENTO#")));
            if (inicio != null) {
                pedido.exclusiveStartKey(inicio);
            }
            ScanResponse resp = dynamo.scan(pedido.build());
            for (Map<String, AttributeValue> item : resp.items()) {
                // Devuelvo el mismo JSON que la versión SQLite: id, correo, exitoso, fecha
                Map<String, Object> fila = new LinkedHashMap<>();
                fila.put("id", Long.parseLong(item.get("id").n()));
                fila.put("correo", item.get("correo").s());
                fila.put("exitoso", Integer.parseInt(item.get("exitoso").n()));
                fila.put("fecha", item.get("fecha").s());
                lista.add(fila);
            }
            inicio = resp.hasLastEvaluatedKey() && !resp.lastEvaluatedKey().isEmpty() ? resp.lastEvaluatedKey() : null;
        } while (inicio != null);
        lista.sort(Comparator.comparingLong((Map<String, Object> f) -> (Long) f.get("id")).reversed());
        return lista;
    }
}
