# Microservicios en AWS ECS Fargate con DynamoDB

Son las mismas cuatro APIs de la actividad anterior: cada una está en un lenguaje distinto, tiene su propia base y corre en su propio contenedor. En mi PC uso SQLite con Docker Compose. En AWS las mismas imágenes corren en Amazon ECS con Fargate y guardan los datos en Amazon DynamoDB.

No mantengo dos versiones del código. Cada API lee la variable `DB_ENGINE`: con `sqlite` usa el archivo `.db` del volumen y con `dynamodb` usa su tabla en AWS.

| API | Lenguaje | Puerto | Local (SQLite) | AWS (DynamoDB) | Clave de partición |
|---|---|---|---|---|---|
| Users API | Python (FastAPI) | 8000 | `users.db` | `users_table` | `id` (N) |
| Auth API | Java (Spring Boot) | 8001 | `auth.db` | `auth_table` | `pk` (S) |
| Orders API | Go | 8002 | `orders.db` | `orders_table` | `id` (N) |
| Products API | JavaScript (Node + Express) | 8003 | `products.db` | `products_table` | `id` (N) |

## Arquitectura

```
                      Internet
                         │  TCP 8000-8003 (grupo de seguridad microservicios-ecs-sg)
        ┌────────────────┼──────────────────────────────────────┐
        │  VPC por defecto · subredes públicas                  │
        │  Clúster ECS microservicios-cluster (Fargate)         │
        │                                                       │
        │  users-api ──► users_table      rol users-api-task-role
        │  auth-api  ──► auth_table       rol auth-api-task-role
        │  orders-api ─► orders_table     rol orders-api-task-role
        │  products-api► products_table   rol products-api-task-role
        └───────────────────────────────────────────────────────┘
   ECR: una imagen por servicio        CloudWatch Logs: /ecs/<servicio>
```

- **ECR:** un repositorio privado por microservicio. ECS baja la imagen con el rol de ejecución `microservicios-ecs-execution-role`, que también envía los logs a CloudWatch.
- **Fargate:** un servicio por API con una tarea y una IP pública. No hay instancias EC2 que administrar.
- **DynamoDB:** cuatro tablas con capacidad aprovisionada de 5 RCU y 5 WCU cada una. En total son 20 y 20, dentro de las 25 que DynamoDB da gratis.
- **IAM:** cada tarea tiene su propio rol, y ese rol solo permite `GetItem`, `PutItem`, `UpdateItem`, `DeleteItem` y `Scan` sobre su tabla. Si Users API intentara escribir en `orders_table`, AWS se lo negaría. El código no lleva credenciales: los SDK las toman del rol de la tarea.

Elegí DynamoDB en vez de RDS por tres razones. No necesito usuarios ni contraseñas de base de datos, así que no hay nada sensible que esconder del repositorio. Los permisos por tabla se resuelven con IAM. Y no hay una instancia encendida cobrando por hora.

### Ids autoincrementales en DynamoDB

DynamoDB no tiene `AUTOINCREMENT`. Para que el JSON sea igual en local y en AWS, cada tabla guarda un item contador (el `id = 0`, o `pk = CONTADOR` en Auth) y le sumo 1 con `UpdateItem ... ADD` antes de cada inserción. Ese item no aparece en los listados.

Auth API guarda todo en `auth_table` con prefijos en la clave: `CRED#correo` para las credenciales e `INTENTO#n` para cada intento de login.

## Estructura

```
microservicios-ecs-fargate/
├── docker-compose.yml
├── users-api/      main.py · repositorio.py · requirements.txt · Dockerfile
├── auth-api/       pom.xml · src/ (controlador + repositorios SQLite y DynamoDB) · Dockerfile
├── orders-api/     main.go · repositorio.go · go.mod · Dockerfile
└── products-api/   server.js · repositorio.js · package.json · Dockerfile
```

En cada API, `repositorio.*` es lo único que cambia entre motores. Las rutas no saben dónde se guardan los datos.

## 1. Ejecución local con Docker Compose

Necesito Docker Desktop con el motor encendido. Desde la raíz del repositorio:

```
docker compose up --build -d
docker compose ps
```

Los cuatro contenedores deben aparecer en `running`. La primera vez Auth API tarda varios minutos porque Maven descarga Spring Boot y el SDK de AWS.

Cada API responde en su ruta de salud con `"base_datos": "sqlite"`:

```
curl http://localhost:8000/
curl http://localhost:8001/auth/health
curl http://localhost:8002/
curl http://localhost:8003/
```

Ejemplos (en PowerShell se escribe `curl.exe`):

```
curl -X POST http://localhost:8000/usuarios -H "Content-Type: application/json" -d "{\"nombre\":\"Elian\",\"correo\":\"elian@uide.edu.ec\",\"password\":\"1234\"}"
curl -X POST http://localhost:8001/auth/login -H "Content-Type: application/json" -d "{\"correo\":\"admin@uide.edu.ec\",\"password\":\"admin123\"}"
curl -X POST http://localhost:8002/pedidos -H "Content-Type: application/json" -d "{\"cliente\":\"Elian\",\"producto\":\"Mouse\",\"cantidad\":2,\"total\":31}"
curl -X POST http://localhost:8003/productos -H "Content-Type: application/json" -d "{\"nombre\":\"Mouse\",\"precio\":15.5,\"stock\":10}"
```

Para comprobar la persistencia local borro y vuelvo a crear los contenedores. Los datos siguen porque están en los volúmenes:

```
docker compose down
docker compose up -d
curl http://localhost:8002/pedidos
```

## 2. Despliegue en AWS

Hice el despliegue desde AWS CloudShell con la AWS CLI, sin access keys en ningún archivo:

1. Creé las 4 tablas DynamoDB, una por microservicio.
2. Creé un repositorio ECR por API, construí cada imagen, la etiqueté y la subí.
3. Creé el rol de ejecución de ECS y un rol de tarea por API, limitado a su tabla.
4. Creé un grupo de logs `/ecs/<servicio>` por API en CloudWatch.
5. Creé un grupo de seguridad en la VPC por defecto con TCP 8000-8003.
6. Creé el clúster `microservicios-cluster` y una definición de tarea por API con `DB_ENGINE=dynamodb` y `DYNAMODB_TABLE=<su tabla>`.
7. Creé 4 servicios Fargate con una tarea cada uno e IP pública.

Para validar probé el CRUD de las cuatro APIs con sus IP públicas, revisé los items en DynamoDB y los logs en CloudWatch, simulé con IAM que cada rol solo puede usar su tabla y detuve las tareas para comprobar que los datos siguen después del reemplazo. Al terminar eliminé todos los recursos.

## Costos

| Recurso | Costo aproximado |
|---|---|
| Fargate: 3 tareas de 0.25 vCPU/0.5 GB + Auth con 0.5 vCPU/1 GB | ~0.06 USD por hora |
| 4 IPv4 públicas | ~0.02 USD por hora |
| DynamoDB (20 RCU/20 WCU, pocos MB) | 0, dentro de la capa gratuita |
| ECR (~0.5 GB de imágenes) | centavos al mes; las borro al terminar |

Con el despliegue encendido unas tres horas, el total queda por debajo de 0.30 USD.

## Seguridad

- No hay credenciales, contraseñas ni access keys en el repositorio. Los contenedores usan roles IAM.
- El grupo de seguridad solo abre los puertos 8000-8003.
- `.gitignore` deja fuera los `.db`, `node_modules/`, `target/`, `.env` y `.pem`.
