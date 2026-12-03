import hashlib
import secrets

from fastapi import FastAPI, HTTPException
from pydantic import BaseModel

from repositorio import CorreoDuplicado, crear_repositorio

app = FastAPI(title="Users API")

# Local: DB_ENGINE=sqlite (data/users.db). AWS: DB_ENGINE=dynamodb (tabla users_table).
repo = crear_repositorio()


class UsuarioCrear(BaseModel):
    nombre: str
    correo: str
    password: str


class UsuarioActualizar(BaseModel):
    nombre: str | None = None
    correo: str | None = None
    password: str | None = None


def hashear(password: str) -> str:
    # No guardo la contraseña en texto plano. Le pongo una sal aleatoria y
    # guardo "sal$hash" en el mismo campo.
    sal = secrets.token_hex(8)
    h = hashlib.pbkdf2_hmac("sha256", password.encode(), sal.encode(), 100_000).hex()
    return f"{sal}${h}"


def publico(usuario):
    # Nunca devuelvo el hash en la respuesta JSON.
    return {k: usuario[k] for k in ("id", "nombre", "correo", "creado")}


@app.get("/")
def estado():
    return {"servicio": "users-api", "estado": "ok", "base_datos": repo.motor}


@app.post("/usuarios", status_code=201)
def crear_usuario(datos: UsuarioCrear):
    try:
        return publico(repo.crear(datos.nombre, datos.correo, hashear(datos.password)))
    except CorreoDuplicado:
        raise HTTPException(409, "Ya existe un usuario con ese correo")


@app.get("/usuarios")
def listar_usuarios():
    return [publico(u) for u in repo.listar()]


@app.get("/usuarios/{usuario_id}")
def obtener_usuario(usuario_id: int):
    usuario = repo.obtener(usuario_id)
    if not usuario:
        raise HTTPException(404, "Usuario no encontrado")
    return publico(usuario)


@app.put("/usuarios/{usuario_id}")
def actualizar_usuario(usuario_id: int, datos: UsuarioActualizar):
    obtener_usuario(usuario_id)
    # Solo actualizo los campos que llegan en el JSON; los demás se quedan igual.
    cambios = datos.model_dump(exclude_none=True)
    if "password" in cambios:
        cambios["password_hash"] = hashear(cambios.pop("password"))
    if cambios:
        try:
            repo.actualizar(usuario_id, cambios)
        except CorreoDuplicado:
            raise HTTPException(409, "Ya existe un usuario con ese correo")
    return obtener_usuario(usuario_id)


@app.delete("/usuarios/{usuario_id}")
def eliminar_usuario(usuario_id: int):
    obtener_usuario(usuario_id)
    repo.eliminar(usuario_id)
    return {"mensaje": f"Usuario {usuario_id} eliminado"}
