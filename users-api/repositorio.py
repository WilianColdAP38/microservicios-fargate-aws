# Aquí está todo el acceso a datos de Users API. main.py no sabe si guarda en
# SQLite o en DynamoDB: solo llama a estas funciones. La variable DB_ENGINE decide.
import os
import sqlite3
from datetime import datetime, timezone

DB_ENGINE = os.getenv("DB_ENGINE", "sqlite").lower()
DB_PATH = os.getenv("DB_PATH", "data/users.db")
TABLA = os.getenv("DYNAMODB_TABLE", "users_table")

COLUMNAS = ("id", "nombre", "correo", "password_hash", "creado")


class CorreoDuplicado(Exception):
    pass


def ahora():
    # Mismo formato que CURRENT_TIMESTAMP de SQLite, para que el JSON sea igual en los dos motores
    return datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M:%S")


# ---------- SQLite (entorno local) ----------
class RepoSQLite:
    motor = "sqlite"

    def __init__(self):
        os.makedirs(os.path.dirname(DB_PATH) or ".", exist_ok=True)
        with self._conectar() as conn:
            conn.execute("""
                CREATE TABLE IF NOT EXISTS usuarios (
                    id INTEGER PRIMARY KEY AUTOINCREMENT,
                    nombre TEXT NOT NULL,
                    correo TEXT NOT NULL UNIQUE,
                    password_hash TEXT NOT NULL,
                    creado TEXT DEFAULT CURRENT_TIMESTAMP
                )""")

    def _conectar(self):
        conn = sqlite3.connect(DB_PATH)
        conn.row_factory = sqlite3.Row
        return conn

    def crear(self, nombre, correo, password_hash):
        try:
            with self._conectar() as conn:
                cur = conn.execute(
                    "INSERT INTO usuarios (nombre, correo, password_hash) VALUES (?, ?, ?)",
                    (nombre, correo, password_hash),
                )
        except sqlite3.IntegrityError:
            raise CorreoDuplicado()
        # Consulto fuera del with: ahí la inserción ya está confirmada (commit)
        return self.obtener(cur.lastrowid)

    def listar(self):
        with self._conectar() as conn:
            return [dict(f) for f in conn.execute("SELECT * FROM usuarios ORDER BY id").fetchall()]

    def obtener(self, usuario_id):
        with self._conectar() as conn:
            fila = conn.execute("SELECT * FROM usuarios WHERE id = ?", (usuario_id,)).fetchone()
        return dict(fila) if fila else None

    def actualizar(self, usuario_id, cambios):
        sets = ", ".join(f"{campo} = ?" for campo in cambios)
        try:
            with self._conectar() as conn:
                conn.execute(f"UPDATE usuarios SET {sets} WHERE id = ?", (*cambios.values(), usuario_id))
        except sqlite3.IntegrityError:
            raise CorreoDuplicado()

    def eliminar(self, usuario_id):
        with self._conectar() as conn:
            conn.execute("DELETE FROM usuarios WHERE id = ?", (usuario_id,))


# ---------- DynamoDB (AWS) ----------
class RepoDynamo:
    # El item con id = 0 no es un usuario: es el contador que me da ids 1, 2, 3...
    # como el AUTOINCREMENT de SQLite. Así el JSON no cambia entre local y AWS.
    CONTADOR = 0
    motor = "dynamodb"

    def __init__(self):
        import boto3
        from boto3.dynamodb.conditions import Attr

        self.Attr = Attr
        # No paso credenciales: en Fargate boto3 las toma del rol IAM de la tarea
        self.tabla = boto3.resource("dynamodb").Table(TABLA)

    def _a_dict(self, item):
        # DynamoDB devuelve los números como Decimal; los paso a int para el JSON
        return {**item, "id": int(item["id"])}

    def _scan(self, filtro):
        items, kwargs = [], {"FilterExpression": filtro}
        while True:
            resp = self.tabla.scan(**kwargs)
            items += resp["Items"]
            if "LastEvaluatedKey" not in resp:
                return [self._a_dict(i) for i in items]
            kwargs["ExclusiveStartKey"] = resp["LastEvaluatedKey"]

    def _correo_en_uso(self, correo, excepto_id=None):
        return any(u["id"] != excepto_id for u in self._scan(self.Attr("correo").eq(correo) & self.Attr("id").gt(0)))

    def _siguiente_id(self):
        resp = self.tabla.update_item(
            Key={"id": self.CONTADOR},
            UpdateExpression="ADD ultimo :uno",
            ExpressionAttributeValues={":uno": 1},
            ReturnValues="UPDATED_NEW",
        )
        return int(resp["Attributes"]["ultimo"])

    def crear(self, nombre, correo, password_hash):
        if self._correo_en_uso(correo):
            raise CorreoDuplicado()
        item = {"id": self._siguiente_id(), "nombre": nombre, "correo": correo,
                "password_hash": password_hash, "creado": ahora()}
        self.tabla.put_item(Item=item)
        return item

    def listar(self):
        return sorted(self._scan(self.Attr("id").gt(0)), key=lambda u: u["id"])

    def obtener(self, usuario_id):
        if usuario_id <= 0:
            return None
        item = self.tabla.get_item(Key={"id": usuario_id}).get("Item")
        return self._a_dict(item) if item else None

    def actualizar(self, usuario_id, cambios):
        if "correo" in cambios and self._correo_en_uso(cambios["correo"], excepto_id=usuario_id):
            raise CorreoDuplicado()
        nombres = {f"#{c}": c for c in cambios}
        valores = {f":{c}": v for c, v in cambios.items()}
        self.tabla.update_item(
            Key={"id": usuario_id},
            UpdateExpression="SET " + ", ".join(f"#{c} = :{c}" for c in cambios),
            ExpressionAttributeNames=nombres,
            ExpressionAttributeValues=valores,
        )

    def eliminar(self, usuario_id):
        self.tabla.delete_item(Key={"id": usuario_id})


def crear_repositorio():
    if DB_ENGINE == "dynamodb":
        print(f"[users-api] Usando DynamoDB, tabla {TABLA}")
        return RepoDynamo()
    print(f"[users-api] Usando SQLite en {DB_PATH}")
    return RepoSQLite()
