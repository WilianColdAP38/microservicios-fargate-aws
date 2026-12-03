const express = require('express');
// repositorio.js decide si guardo en SQLite (local) o en DynamoDB (AWS) según DB_ENGINE
const repo = require('./repositorio');

const app = express();
app.use(express.json());

// Valido aquí lo mínimo: nombre obligatorio, y que precio y stock no sean negativos
function invalido({ nombre, precio, stock }, parcial = false) {
  if (!parcial && (!nombre || precio === undefined)) return 'nombre y precio son obligatorios';
  if (precio !== undefined && (typeof precio !== 'number' || precio < 0)) return 'precio debe ser un número mayor o igual a 0';
  if (stock !== undefined && (!Number.isInteger(stock) || stock < 0)) return 'stock debe ser un entero mayor o igual a 0';
  return null;
}

app.get('/', (req, res) => res.json({ servicio: 'products-api', estado: 'ok', base_datos: repo.motor }));

app.post('/productos', async (req, res) => {
  const error = invalido(req.body);
  if (error) return res.status(400).json({ error });
  const { nombre, descripcion = '', precio, stock = 0 } = req.body;
  res.status(201).json(await repo.crear({ nombre, descripcion, precio, stock }));
});

app.get('/productos', async (req, res) => {
  res.json(await repo.listar());
});

app.get('/productos/:id', async (req, res) => {
  const producto = await repo.obtener(Number(req.params.id));
  if (!producto) return res.status(404).json({ error: 'Producto no encontrado' });
  res.json(producto);
});

app.put('/productos/:id', async (req, res) => {
  const actual = await repo.obtener(Number(req.params.id));
  if (!actual) return res.status(404).json({ error: 'Producto no encontrado' });
  const error = invalido(req.body, true);
  if (error) return res.status(400).json({ error });
  // Mezclo lo que ya estaba guardado con lo que llega; así el PUT puede cambiar un solo campo
  const { nombre, descripcion, precio, stock } = { ...actual, ...req.body };
  res.json(await repo.guardar({ id: actual.id, nombre, descripcion, precio, stock }));
});

app.delete('/productos/:id', async (req, res) => {
  const borrado = await repo.eliminar(Number(req.params.id));
  if (!borrado) return res.status(404).json({ error: 'Producto no encontrado' });
  res.json({ mensaje: `Producto ${req.params.id} eliminado` });
});

// Express 5 manda aquí los errores de las rutas async (por ejemplo, un permiso de DynamoDB que falta)
app.use((err, req, res, next) => {
  console.error(err);
  res.status(500).json({ error: err.message });
});

app.listen(8003, () => console.log('Products API escuchando en el puerto 8003'));
