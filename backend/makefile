# Defaults, overridden by ../.env if it exists
DB_USER     ?= postgres
DB_PASSWORD ?= postgres
DB_NAME     ?= pulsepay
DB_SSLMODE  ?= disable

-include ../.env

# goose runs on the host, so use the published port, not postgres:5432
DB_HOST_PORT ?= localhost:54322
DB_URL = postgres://$(strip $(DB_USER)):$(strip $(DB_PASSWORD))@$(DB_HOST_PORT)/$(strip $(DB_NAME))?sslmode=$(strip $(DB_SSLMODE))
GOOSE  = goose -dir migrations postgres "$(DB_URL)"

CSV_OUT ?= ../payouts.csv

.PHONY: migrate-up migrate-down migrate-status migrate-new generate-csv

migrate-up:
	$(GOOSE) up

migrate-down:
	$(GOOSE) down

migrate-status:
	$(GOOSE) status

migrate-new:
	goose -dir migrations create $(name) sql

generate-csv:
	go run ./cmd/generate-payouts > $(CSV_OUT)