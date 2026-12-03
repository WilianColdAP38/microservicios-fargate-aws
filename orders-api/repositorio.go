package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	// Elegí este driver porque está escrito en Go puro. El de mattn necesita un
	// compilador de C (CGO) y eso complica el Dockerfile.
	_ "modernc.org/sqlite"
)

// main.go solo conoce esta interfaz. Por debajo puede estar SQLite o DynamoDB.
type Repositorio interface {
	Motor() string
	Crear(p Pedido) (Pedido, error)
	Listar() ([]Pedido, error)
	Obtener(id int64) (Pedido, bool, error)
	CambiarEstado(id int64, estado string) (Pedido, bool, error)
	Eliminar(id int64) (bool, error)
}

func nuevoRepositorio() Repositorio {
	if os.Getenv("DB_ENGINE") == "dynamodb" {
		tabla := os.Getenv("DYNAMODB_TABLE")
		if tabla == "" {
			tabla = "orders_table"
		}
		log.Println("[orders-api] Usando DynamoDB, tabla", tabla)
		return nuevoRepoDynamo(tabla)
	}
	ruta := os.Getenv("DB_PATH")
	if ruta == "" {
		ruta = "data/orders.db"
	}
	log.Println("[orders-api] Usando SQLite en", ruta)
	return nuevoRepoSQLite(ruta)
}

// Mismo formato que CURRENT_TIMESTAMP de SQLite
func ahora() string {
	return time.Now().UTC().Format("2006-01-02 15:04:05")
}

// ---------- SQLite (entorno local) ----------

type repoSQLite struct{ db *sql.DB }

func nuevoRepoSQLite(ruta string) *repoSQLite {
	os.MkdirAll(filepath.Dir(ruta), 0o755)
	db, err := sql.Open("sqlite", ruta)
	if err != nil {
		log.Fatal(err)
	}
	// SQLite acepta un solo escritor a la vez; con una conexión evito errores de "database is locked"
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS pedidos (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		cliente TEXT NOT NULL,
		producto TEXT NOT NULL,
		cantidad INTEGER NOT NULL,
		total REAL NOT NULL,
		estado TEXT NOT NULL DEFAULT 'pendiente',
		fecha TEXT DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		log.Fatal(err)
	}
	return &repoSQLite{db: db}
}

func (r *repoSQLite) Motor() string { return "sqlite" }

func (r *repoSQLite) Crear(p Pedido) (Pedido, error) {
	res, err := r.db.Exec("INSERT INTO pedidos (cliente, producto, cantidad, total) VALUES (?, ?, ?, ?)",
		p.Cliente, p.Producto, p.Cantidad, p.Total)
	if err != nil {
		return Pedido{}, err
	}
	id, _ := res.LastInsertId()
	creado, _, err := r.Obtener(id)
	return creado, err
}

func (r *repoSQLite) Listar() ([]Pedido, error) {
	filas, err := r.db.Query("SELECT id, cliente, producto, cantidad, total, estado, fecha FROM pedidos ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer filas.Close()
	pedidos := []Pedido{}
	for filas.Next() {
		var p Pedido
		filas.Scan(&p.ID, &p.Cliente, &p.Producto, &p.Cantidad, &p.Total, &p.Estado, &p.Fecha)
		pedidos = append(pedidos, p)
	}
	return pedidos, nil
}

func (r *repoSQLite) Obtener(id int64) (Pedido, bool, error) {
	var p Pedido
	err := r.db.QueryRow("SELECT id, cliente, producto, cantidad, total, estado, fecha FROM pedidos WHERE id = ?", id).
		Scan(&p.ID, &p.Cliente, &p.Producto, &p.Cantidad, &p.Total, &p.Estado, &p.Fecha)
	if errors.Is(err, sql.ErrNoRows) {
		return p, false, nil
	}
	return p, err == nil, err
}

func (r *repoSQLite) CambiarEstado(id int64, estado string) (Pedido, bool, error) {
	res, err := r.db.Exec("UPDATE pedidos SET estado = ? WHERE id = ?", estado, id)
	if err != nil {
		return Pedido{}, false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Pedido{}, false, nil
	}
	return r.Obtener(id)
}

func (r *repoSQLite) Eliminar(id int64) (bool, error) {
	res, err := r.db.Exec("DELETE FROM pedidos WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ---------- DynamoDB (AWS) ----------

// El item con id = 0 es el contador que me da ids 1, 2, 3... como el AUTOINCREMENT de SQLite
const idContador = 0

type repoDynamo struct {
	cliente *dynamodb.Client
	tabla   string
}

func nuevoRepoDynamo(tabla string) *repoDynamo {
	// Sin credenciales en el código: en Fargate el SDK las toma del rol IAM de la tarea
	cfg, err := config.LoadDefaultConfig(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	return &repoDynamo{cliente: dynamodb.NewFromConfig(cfg), tabla: tabla}
}

func (r *repoDynamo) Motor() string { return "dynamodb" }

func clave(id int64) map[string]types.AttributeValue {
	return map[string]types.AttributeValue{"id": &types.AttributeValueMemberN{Value: strconv.FormatInt(id, 10)}}
}

func (r *repoDynamo) siguienteID(ctx context.Context) (int64, error) {
	out, err := r.cliente.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 aws.String(r.tabla),
		Key:                       clave(idContador),
		UpdateExpression:          aws.String("ADD ultimo :uno"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":uno": &types.AttributeValueMemberN{Value: "1"}},
		ReturnValues:              types.ReturnValueUpdatedNew,
	})
	if err != nil {
		return 0, err
	}
	var v struct {
		Ultimo int64 `dynamodbav:"ultimo"`
	}
	err = attributevalue.UnmarshalMap(out.Attributes, &v)
	return v.Ultimo, err
}

func (r *repoDynamo) Crear(p Pedido) (Pedido, error) {
	ctx := context.Background()
	id, err := r.siguienteID(ctx)
	if err != nil {
		return Pedido{}, err
	}
	p.ID, p.Estado, p.Fecha = id, "pendiente", ahora()
	item, err := attributevalue.MarshalMap(p)
	if err != nil {
		return Pedido{}, err
	}
	_, err = r.cliente.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(r.tabla), Item: item})
	return p, err
}

func (r *repoDynamo) Listar() ([]Pedido, error) {
	pedidos := []Pedido{}
	paginas := dynamodb.NewScanPaginator(r.cliente, &dynamodb.ScanInput{
		TableName:                 aws.String(r.tabla),
		FilterExpression:          aws.String("id > :cero"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":cero": &types.AttributeValueMemberN{Value: "0"}},
	})
	for paginas.HasMorePages() {
		pagina, err := paginas.NextPage(context.Background())
		if err != nil {
			return nil, err
		}
		var lote []Pedido
		if err := attributevalue.UnmarshalListOfMaps(pagina.Items, &lote); err != nil {
			return nil, err
		}
		pedidos = append(pedidos, lote...)
	}
	sort.Slice(pedidos, func(i, j int) bool { return pedidos[i].ID < pedidos[j].ID })
	return pedidos, nil
}

func (r *repoDynamo) Obtener(id int64) (Pedido, bool, error) {
	var p Pedido
	if id <= 0 {
		return p, false, nil
	}
	out, err := r.cliente.GetItem(context.Background(), &dynamodb.GetItemInput{TableName: aws.String(r.tabla), Key: clave(id)})
	if err != nil || out.Item == nil {
		return p, false, err
	}
	err = attributevalue.UnmarshalMap(out.Item, &p)
	return p, err == nil, err
}

func (r *repoDynamo) CambiarEstado(id int64, estado string) (Pedido, bool, error) {
	if _, existe, err := r.Obtener(id); !existe || err != nil {
		return Pedido{}, false, err
	}
	_, err := r.cliente.UpdateItem(context.Background(), &dynamodb.UpdateItemInput{
		TableName:                 aws.String(r.tabla),
		Key:                       clave(id),
		UpdateExpression:          aws.String("SET estado = :e"),
		ExpressionAttributeValues: map[string]types.AttributeValue{":e": &types.AttributeValueMemberS{Value: estado}},
	})
	if err != nil {
		return Pedido{}, false, err
	}
	return r.Obtener(id)
}

func (r *repoDynamo) Eliminar(id int64) (bool, error) {
	if id <= 0 {
		return false, nil
	}
	out, err := r.cliente.DeleteItem(context.Background(), &dynamodb.DeleteItemInput{
		TableName:    aws.String(r.tabla),
		Key:          clave(id),
		ReturnValues: types.ReturnValueAllOld,
	})
	if err != nil {
		return false, err
	}
	return len(out.Attributes) > 0, nil
}
