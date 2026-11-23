# painel-jogos — tudo roda em container: a máquina não precisa ter Go nem Node.
#
#   make up        sobe o painel (build + compose up) e abre na 8099
#   make rebuild   rebuild da imagem e troca o container (é o "atualizar")
#   make down      derruba o painel (os servidores de jogo continuam no ar)
#   make logs      acompanha o log do painel
#   make teste     roda os testes (inclui o que prova que recriar não perde o mundo)
#   make exe       gera o .exe para Windows em dist/

SHELL  := /bin/sh
RAIZ   := $(shell pwd)
VERSAO ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo fase1)

IMG_GO   := golang:alpine
IMG_NODE := node:22-alpine

# Pasta de dados em uso no dragon (banco + mundos). Fica no HD grande.
DADOS ?= /home/edu/hd/jogos/painel

# Go em container, com cache de módulos e de build em volumes.
GO := docker run --rm \
	-v $(RAIZ):/src \
	-v painel-gocache:/go/pkg/mod \
	-v painel-gobuild:/root/.cache/go-build \
	-w /src -e GOFLAGS=-buildvcs=false -e CGO_ENABLED=0 $(IMG_GO)

# Idem, mas com acesso ao Docker: o teste de recriar precisa dele.
GO_DOCKER := docker run --rm \
	-v $(RAIZ):/src \
	-v painel-gocache:/go/pkg/mod \
	-v painel-gobuild:/root/.cache/go-build \
	-v /var/run/docker.sock:/var/run/docker.sock \
	-v $(DADOS)/teste:$(DADOS)/teste \
	-e PAINEL_TESTE_PASTA=$(DADOS)/teste \
	-w /src -e GOFLAGS=-buildvcs=false -e CGO_ENABLED=0 $(IMG_GO)

# Node em container, com cache do npm em volume.
NPM := docker run --rm \
	-v $(RAIZ)/web:/web \
	-v painel-npmcache:/root/.npm \
	-w /web $(IMG_NODE)

.PHONY: ajuda
ajuda:
	@sed -n '1,10p' Makefile | sed 's/^# \?//'

# ----------------------------------------------------------------- operação

.PHONY: up
up: ## sobe o painel
	docker compose up -d --build
	@echo
	@echo "painel: http://localhost:8099"
	@echo "na LAN e no Tailscale: http://100.64.242.108:8099"
	@echo "primeira vez? a tela pede para definir a senha."

.PHONY: rebuild
rebuild: ## atualiza: rebuild da imagem e troca o container
	docker compose up -d --build --force-recreate
	@docker compose ps

.PHONY: down
down: ## derruba o painel (não derruba os servidores de jogo)
	docker compose down

.PHONY: restart
restart: ## reinicia só o painel, sem rebuild
	docker compose restart painel

.PHONY: logs
logs: ## acompanha o log do painel
	docker compose logs -f painel

.PHONY: estado
estado: ## estado do painel e dos servidores de jogo
	@docker compose ps
	@docker ps -a --filter label=painel-jogos.servidor \
		--format 'table {{.Names}}\t{{.Status}}\t{{.Image}}'

.PHONY: stats
stats: ## RAM do painel e dos servidores de jogo
	@docker stats --no-stream --format \
		'table {{.Name}}\t{{.MemUsage}}\t{{.CPUPerc}}' \
		painel-jogos $$(docker ps -q --filter label=painel-jogos.servidor) 2>/dev/null \
		|| docker stats --no-stream --format 'table {{.Name}}\t{{.MemUsage}}\t{{.CPUPerc}}' painel-jogos

.PHONY: banco
banco: ## abre o sqlite do painel (em container, sem instalar nada)
	docker run --rm -it -v $(DADOS):$(DADOS) -w $(DADOS) \
		keinos/sqlite3 sqlite3 $(DADOS)/painel.db

# -------------------------------------------------------------- demonstração

.PHONY: seed
seed: ## enche o banco com dados de demonstração (servidores, jogadores, semanas de sessões)
	docker compose exec painel painel semear --demo --dados $(DADOS)

.PHONY: seed-limpar
seed-limpar: ## apaga só os dados de demonstração
	docker compose exec painel painel semear --limpar --dados $(DADOS)

.PHONY: capturas
capturas: ## tira screenshots de todas as telas (claro, escuro e celular)
	./ferramentas/capturas.sh

# ---------------------------------------------------------- desenvolvimento

.PHONY: web
web: ## build do frontend (Vite) para web/dist
	$(NPM) npm ci --no-audit --no-fund
	$(NPM) npm run build

.PHONY: web-dev
web-dev: ## vite dev na 5180, com proxy para a API na 8099
	docker run --rm -it -p 5180:5180 \
		-v $(RAIZ)/web:/web -v painel-npmcache:/root/.npm \
		-w /web --network host $(IMG_NODE) npm run dev -- --host

.PHONY: build
build: web ## binário Linux em bin/painel (com o frontend embutido)
	cp -r web/dist/. internal/web/dist/
	$(GO) go build -trimpath -ldflags="-s -w -X main.versao=$(VERSAO)" \
		-o bin/painel ./cmd/painel
	@ls -lh bin/painel

.PHONY: exe
exe: web ## .exe para Windows em dist/ (binário único, sem cgo, frontend embutido)
	cp -r web/dist/. internal/web/dist/
	docker run --rm \
		-v $(RAIZ):/src \
		-v painel-gocache:/go/pkg/mod \
		-v painel-gobuild:/root/.cache/go-build \
		-w /src -e GOFLAGS=-buildvcs=false \
		-e CGO_ENABLED=0 -e GOOS=windows -e GOARCH=amd64 $(IMG_GO) \
		go build -trimpath -ldflags="-s -w -X main.versao=$(VERSAO)" \
			-o dist/painel-jogos-windows-amd64.exe ./cmd/painel
	@ls -lh dist/painel-jogos-windows-amd64.exe
	@file dist/painel-jogos-windows-amd64.exe

.PHONY: teste
teste: ## go test (o de recriar precisa do Docker e de $(DADOS)/teste)
	@mkdir -p $(DADOS)/teste
	$(GO_DOCKER) go test ./...

.PHONY: fmt
fmt: ## gofmt
	$(GO) gofmt -w ./cmd ./internal

.PHONY: vet
vet: ## go vet
	$(GO) go vet ./...

.PHONY: tsc
tsc: ## checagem de tipos do frontend
	$(NPM) npx tsc -b

.PHONY: conferir
conferir: fmt vet tsc teste ## tudo: formato, vet, tipos e testes

.PHONY: tidy
tidy: ## go mod tidy
	$(GO) go mod tidy

.PHONY: limpar
limpar: ## limpa artefatos de build
	rm -rf bin dist web/dist
	find internal/web/dist -type f ! -name .gitkeep -delete
