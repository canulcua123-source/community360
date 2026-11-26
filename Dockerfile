# Render construye esta imagen en sus servidores. No hace falta Docker en la computadora.

# 1) Frontend
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# 2) API en Go, binario estático
FROM golang:1.27-alpine AS api
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

# 3) Imagen final mínima: sin shell, usuario sin privilegios y certificados TLS incluidos
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /out/api /api
COPY --from=web /web/dist /web
ENV API_WEB=/web
USER nonroot:nonroot
EXPOSE 10000
ENTRYPOINT ["/api"]
