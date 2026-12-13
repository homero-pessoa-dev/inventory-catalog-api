.PHONY: up down reset logs psql test

up:            ## Build and start the API + PostgreSQL (http://localhost:8080)
	docker compose up --build -d

down:          ## Stop everything (keeps the data)
	docker compose down

reset:         ## Stop everything and delete the database volume
	docker compose down -v

logs:          ## Follow API logs
	docker compose logs -f api

psql:          ## Open a SQL shell in the database
	docker compose exec db psql -U catalog -d catalog

test:          ## Run the integration tests against the compose database
	docker compose up -d db
	DATABASE_URL="postgres://catalog:catalog@localhost:5432/catalog?sslmode=disable" go test ./...
