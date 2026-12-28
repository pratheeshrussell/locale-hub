.PHONY: up down dev-db migrate migrate-status migrate-verify test test-migration test-backend test-ui test-example lint

DATABASE_URL ?= postgres://localehub:localehub_dev_password@localhost:5432/localehub?sslmode=disable

up:
	docker compose up -d --build

down:
	docker compose down

dev-db:
	docker compose -f docker-compose.dev.yml up -d postgres

migrate:
	cd localeHub-migration && DATABASE_URL="$(DATABASE_URL)" go run . up

migrate-status:
	cd localeHub-migration && DATABASE_URL="$(DATABASE_URL)" go run . status

migrate-verify:
	cd localeHub-migration && DATABASE_URL="$(DATABASE_URL)" go run . verify

test-migration:
	cd localeHub-migration && go test -v -race ./...

test-backend:
	cd localeHub-service && go test -v -race ./...

test-ui:
	cd localeHub-ui && npm run type-check && npm run test:unit -- --run

test-example:
	cd examples/ts-localehub && npm test -- --run

test: test-migration test-backend test-ui test-example

lint:
	cd localeHub-ui && npm run lint
