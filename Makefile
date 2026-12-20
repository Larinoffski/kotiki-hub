ENV ?= dev
RELEASE_IMAGE ?= kotiki-hub:local
TEST_ARGS ?= ./...

export APP_ENV = $(ENV)
export HOST_UID := $(shell id -u)
export HOST_GID := $(shell id -g)

COMPOSE = docker compose -f compose.yaml \
	$(if $(filter dev test,$(ENV)),-f compose.dev.yaml) --env-file ".env.$(ENV)"

.PHONY: config up down ps logs test lint fmt serve image hooks

config:
	$(COMPOSE) config --quiet

up:
	$(COMPOSE) up --detach

down:
	$(COMPOSE) down

ps:
	$(COMPOSE) ps

logs:
	$(COMPOSE) logs hub

test: override ENV := test
test:
	$(COMPOSE) exec -T hub sh -ec 'test "$$APP_ENV" = test || { echo "Start the test environment with make up ENV=test" >&2; exit 1; }; exec go test -race "$$@"' sh $(TEST_ARGS)

lint:
	$(COMPOSE) exec -T hub sh -ec 'unformatted=$$(gofmt -l ./cmd); test -z "$$unformatted" || { printf "%s\n" "$$unformatted"; exit 1; }; go vet ./...'

fmt:
	$(COMPOSE) exec -T hub gofmt -w ./cmd

serve:
	$(COMPOSE) exec -T hub go run ./cmd/hub

image:
	docker build --file docker/hub/Dockerfile --tag "$(RELEASE_IMAGE)" .

hooks:
	git config --local core.hooksPath .githooks
