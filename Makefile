.PHONY: up up-split down dev-db build-image build-migration build-service build-ui build-split build-all migrate migrate-status migrate-verify test test-migration test-backend test-ui test-example lint

DATABASE_URL ?= postgres://localehub:localehub_dev_password@localhost:5432/localehub?sslmode=disable
TAG ?= latest
REGISTRY ?=
PLATFORM ?=

up:
	docker compose up -d --build

up-split:
	docker compose -f docker-compose.split.yml up -d --build

down:
	docker compose down

dev-db:
	docker compose -f docker-compose.dev.yml up -d postgres

build-image:
	TAG="$(TAG)" REGISTRY="$(REGISTRY)" PLATFORM="$(PLATFORM)" ./scripts/build-images.sh all-in-one

build-migration:
	TAG="$(TAG)" REGISTRY="$(REGISTRY)" PLATFORM="$(PLATFORM)" ./scripts/build-images.sh migration

build-service:
	TAG="$(TAG)" REGISTRY="$(REGISTRY)" PLATFORM="$(PLATFORM)" ./scripts/build-images.sh service

build-ui:
	TAG="$(TAG)" REGISTRY="$(REGISTRY)" PLATFORM="$(PLATFORM)" ./scripts/build-images.sh ui

build-split:
	TAG="$(TAG)" REGISTRY="$(REGISTRY)" PLATFORM="$(PLATFORM)" ./scripts/build-images.sh split

build-all:
	TAG="$(TAG)" REGISTRY="$(REGISTRY)" PLATFORM="$(PLATFORM)" ./scripts/build-images.sh all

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
