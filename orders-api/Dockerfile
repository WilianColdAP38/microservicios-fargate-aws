# Etapa 1: compilo con la imagen de Go. go mod tidy descarga SQLite y el SDK de AWS y genera el go.sum
FROM golang:1.25-alpine AS build
WORKDIR /app
COPY go.mod *.go ./
RUN go mod tidy && CGO_ENABLED=0 go build -o orders-api .
# Etapa 2: solo copio el binario; la imagen que sube a ECR pesa ~20 MB en vez de ~300 MB
FROM alpine:3.22
WORKDIR /app
COPY --from=build /app/orders-api .
EXPOSE 8002
CMD ["./orders-api"]
