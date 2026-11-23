# syntax=docker/dockerfile:1
#
# Build em três estágios. A máquina não precisa ter Go nem Node: tudo é
# compilado em container e o que sobra é um binário único, sem runtime de
# Node e sem cgo.

# ---------------------------------------------------------------- frontend
FROM node:22-alpine AS frontend
WORKDIR /web
# package.json e lock primeiro: muda pouco, aproveita o cache de camada.
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# -------------------------------------------------------------- controlador
FROM golang:alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
# O dist entra aqui para o embed.FS do pacote web achar os arquivos.
COPY --from=frontend /web/dist/ internal/web/dist/
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
      -trimpath -ldflags="-s -w -X main.version=${VERSION}" \
      -o /painel ./cmd/panel

# -------------------------------------------------------------------- final
FROM alpine:3.21
# ca-certificates para o pull de imagem; tzdata para o log sair no horário
# de Brasília em vez de UTC.
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=America/Sao_Paulo
WORKDIR /app
COPY --from=backend /painel /usr/local/bin/painel
# 8099 = painel web; 25565 = gateway do Minecraft.
EXPOSE 8099 25565
ENTRYPOINT ["painel"]
CMD ["servir", "-config", "/app/config.toml"]
