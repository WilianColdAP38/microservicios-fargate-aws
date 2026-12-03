// Todo el acceso a datos de Products API está aquí. server.js llama a estas
// funciones sin saber el motor: DB_ENGINE=sqlite en local, DB_ENGINE=dynamodb en AWS.
const DB_ENGINE = (process.env.DB_ENGINE || 'sqlite').toLowerCase();
const DB_PATH = process.env.DB_PATH || 'data/products.db';
const TABLA = process.env.DYNAMODB_TABLE || 'products_table';

function repoSQLite() {
  // Uso el SQLite que ya viene en Node 22 y solo lo cargo en modo local
  const fs = require('node:fs');
  const path = require('node:path');
  const { DatabaseSync } = require('node:sqlite');

  fs.mkdirSync(path.dirname(DB_PATH), { recursive: true });
  const db = new DatabaseSync(DB_PATH);
  db.exec(`
    CREATE TABLE IF NOT EXISTS productos (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      nombre TEXT NOT NULL,
      descripcion TEXT,
      precio REAL NOT NULL,
      stock INTEGER NOT NULL DEFAULT 0
    )
  `);

  const buscar = (id) => db.prepare('SELECT * FROM productos WHERE id = ?').get(id);

  return {
    motor: 'sqlite',
    async crear({ nombre, descripcion, precio, stock }) {
      const r = db.prepare('INSERT INTO productos (nombre, descripcion, precio, stock) VALUES (?, ?, ?, ?)')
        .run(nombre, descripcion, precio, stock);
      return buscar(r.lastInsertRowid);
    },
    async listar() {
      return db.prepare('SELECT * FROM productos ORDER BY id').all();
    },
    async obtener(id) {
      return id > 0 ? buscar(id) : undefined;
    },
    async guardar(p) {
      db.prepare('UPDATE productos SET nombre = ?, descripcion = ?, precio = ?, stock = ? WHERE id = ?')
        .run(p.nombre, p.descripcion, p.precio, p.stock, p.id);
      return buscar(p.id);
    },
    async eliminar(id) {
      return id > 0 && db.prepare('DELETE FROM productos WHERE id = ?').run(id).changes > 0;
    },
  };
}

function repoDynamo() {
  const { DynamoDBClient } = require('@aws-sdk/client-dynamodb');
  const {
    DynamoDBDocumentClient, GetCommand, PutCommand, DeleteCommand, ScanCommand, UpdateCommand,
  } = require('@aws-sdk/lib-dynamodb');

  // Sin credenciales en el código: en Fargate el SDK usa el rol IAM de la tarea
  const doc = DynamoDBDocumentClient.from(new DynamoDBClient({}));
  // El item id = 0 es el contador que reemplaza al AUTOINCREMENT de SQLite
  const CONTADOR = 0;

  async function siguienteId() {
    const r = await doc.send(new UpdateCommand({
      TableName: TABLA,
      Key: { id: CONTADOR },
      UpdateExpression: 'ADD ultimo :uno',
      ExpressionAttributeValues: { ':uno': 1 },
      ReturnValues: 'UPDATED_NEW',
    }));
    return r.Attributes.ultimo;
  }

  async function obtener(id) {
    if (!(id > 0)) return undefined;
    const r = await doc.send(new GetCommand({ TableName: TABLA, Key: { id } }));
    return r.Item;
  }

  return {
    motor: 'dynamodb',
    async crear({ nombre, descripcion, precio, stock }) {
      const item = { id: await siguienteId(), nombre, descripcion, precio, stock };
      await doc.send(new PutCommand({ TableName: TABLA, Item: item }));
      return item;
    },
    async listar() {
      const items = [];
      let inicio;
      do {
        const r = await doc.send(new ScanCommand({
          TableName: TABLA,
          FilterExpression: 'id > :cero',
          ExpressionAttributeValues: { ':cero': 0 },
          ExclusiveStartKey: inicio,
        }));
        items.push(...r.Items);
        inicio = r.LastEvaluatedKey;
      } while (inicio);
      return items.sort((a, b) => a.id - b.id);
    },
    obtener,
    async guardar(p) {
      await doc.send(new PutCommand({ TableName: TABLA, Item: p }));
      return p;
    },
    async eliminar(id) {
      if (!(id > 0)) return false;
      const r = await doc.send(new DeleteCommand({ TableName: TABLA, Key: { id }, ReturnValues: 'ALL_OLD' }));
      return Boolean(r.Attributes);
    },
  };
}

const repo = DB_ENGINE === 'dynamodb' ? repoDynamo() : repoSQLite();
console.log(`[products-api] Usando ${repo.motor}${repo.motor === 'dynamodb' ? `, tabla ${TABLA}` : ` en ${DB_PATH}`}`);

module.exports = repo;
