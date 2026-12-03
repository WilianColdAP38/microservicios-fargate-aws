package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
)

type Pedido struct {
	ID       int64   `json:"id" dynamodbav:"id"`
	Cliente  string  `json:"cliente" dynamodbav:"cliente"`
	Producto string  `json:"producto" dynamodbav:"producto"`
	Cantidad int     `json:"cantidad" dynamodbav:"cantidad"`
	Total    float64 `json:"total" dynamodbav:"total"`
	Estado   string  `json:"estado" dynamodbav:"estado"`
	Fecha    string  `json:"fecha" dynamodbav:"fecha"`
}

// Local: DB_ENGINE=sqlite (data/orders.db). AWS: DB_ENGINE=dynamodb (tabla orders_table).
var repo Repositorio

var estadosValidos = map[string]bool{"pendiente": true, "enviado": true, "entregado": true, "cancelado": true}

func main() {
	repo = nuevoRepositorio()

	// Desde Go 1.22 el router estándar acepta el método y {id} en la ruta, así que no necesito Gin ni Mux
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", estado)
	mux.HandleFunc("POST /pedidos", crearPedido)
	mux.HandleFunc("GET /pedidos", listarPedidos)
	mux.HandleFunc("GET /pedidos/{id}", obtenerPedido)
	mux.HandleFunc("PUT /pedidos/{id}", actualizarEstado)
	mux.HandleFunc("DELETE /pedidos/{id}", eliminarPedido)

	log.Println("Orders API escuchando en el puerto 8002")
	log.Fatal(http.ListenAndServe(":8002", mux))
}

func responder(w http.ResponseWriter, codigo int, datos any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(codigo)
	json.NewEncoder(w).Encode(datos)
}

func errorJSON(w http.ResponseWriter, codigo int, mensaje string) {
	responder(w, codigo, map[string]string{"error": mensaje})
}

// Si la base falla (por ejemplo, falta un permiso IAM), lo dejo en el log de CloudWatch y respondo 500
func fallo(w http.ResponseWriter, err error) {
	log.Println("error:", err)
	errorJSON(w, http.StatusInternalServerError, err.Error())
}

// Saco el {id} de la URL. Si no es un número, respondo 400 y el handler se detiene.
func leerID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		errorJSON(w, http.StatusBadRequest, "El id debe ser un número")
		return 0, false
	}
	return id, true
}

func estado(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		errorJSON(w, http.StatusNotFound, "Ruta no encontrada")
		return
	}
	responder(w, http.StatusOK, map[string]string{"servicio": "orders-api", "estado": "ok", "base_datos": repo.Motor()})
}

func crearPedido(w http.ResponseWriter, r *http.Request) {
	var p Pedido
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.Cliente == "" || p.Producto == "" || p.Cantidad <= 0 {
		errorJSON(w, http.StatusBadRequest, "cliente, producto y cantidad (mayor a 0) son obligatorios")
		return
	}
	// Todo pedido nace como pendiente; el estado se cambia después con PUT
	creado, err := repo.Crear(p)
	if err != nil {
		fallo(w, err)
		return
	}
	responder(w, http.StatusCreated, creado)
}

func listarPedidos(w http.ResponseWriter, r *http.Request) {
	pedidos, err := repo.Listar()
	if err != nil {
		fallo(w, err)
		return
	}
	responder(w, http.StatusOK, pedidos)
}

func obtenerPedido(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	p, existe, err := repo.Obtener(id)
	if err != nil {
		fallo(w, err)
		return
	}
	if !existe {
		errorJSON(w, http.StatusNotFound, "Pedido no encontrado")
		return
	}
	responder(w, http.StatusOK, p)
}

func actualizarEstado(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	var cuerpo struct {
		Estado string `json:"estado"`
	}
	json.NewDecoder(r.Body).Decode(&cuerpo)
	if !estadosValidos[cuerpo.Estado] {
		errorJSON(w, http.StatusBadRequest, "estado debe ser: pendiente, enviado, entregado o cancelado")
		return
	}
	p, existe, err := repo.CambiarEstado(id, cuerpo.Estado)
	if err != nil {
		fallo(w, err)
		return
	}
	if !existe {
		errorJSON(w, http.StatusNotFound, "Pedido no encontrado")
		return
	}
	responder(w, http.StatusOK, p)
}

func eliminarPedido(w http.ResponseWriter, r *http.Request) {
	id, ok := leerID(w, r)
	if !ok {
		return
	}
	borrado, err := repo.Eliminar(id)
	if err != nil {
		fallo(w, err)
		return
	}
	if !borrado {
		errorJSON(w, http.StatusNotFound, "Pedido no encontrado")
		return
	}
	responder(w, http.StatusOK, map[string]string{"mensaje": "Pedido " + strconv.FormatInt(id, 10) + " eliminado"})
}
