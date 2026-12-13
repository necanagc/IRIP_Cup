COMPOSE_PROD := docker compose --env-file .env -f docker-compose.yml -f deployments/docker-compose.prod.yml

.PHONY: gen gen-proto gen-proto-py gen-openapi gen-openapi-ts gen-certs tidy seed deploy backup-db ps logs

gen: gen-proto gen-openapi gen-openapi-ts gen-certs

gen-proto:
	protoc --proto_path=contracts/proto \
		--go_out=backend-go/internal/gen --go_opt=module=backend-go/internal/gen \
		--go-grpc_out=backend-go/internal/gen --go-grpc_opt=module=backend-go/internal/gen \
		contracts/proto/ml.proto

gen-proto-py:
	python3 -m grpc_tools.protoc -I contracts/proto \
		--python_out=backend-python \
		--grpc_python_out=backend-python \
		contracts/proto/ml.proto

gen-openapi:
	oapi-codegen -config contracts/openapi/oapi-codegen.yaml contracts/openapi/openapi.yaml

gen-openapi-ts:
	cd frontend && npm run gen:api

gen-certs:
	mkdir -p certs
	openssl genrsa -out certs/private.pem 2048
	openssl rsa -in certs/private.pem -pubout -out certs/public.pem
	chmod 600 certs/private.pem
	chmod 644 certs/public.pem
	@if [ "$$(id -u)" -eq 0 ]; then chown 1000:1000 certs/private.pem certs/public.pem; fi

tidy:
	cd backend-go && go mod tidy

seed:
	cd backend-go && go run ./cmd/seed -pg-host 127.0.0.1

deploy:
	bash deployments/deploy.sh

backup-db:
	mkdir -p backups
	docker exec gostcontrol_db sh -c 'pg_dump -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"' | gzip > backups/gostcontrol_$$(date +%Y%m%d_%H%M%S).sql.gz

ps:
	$(COMPOSE_PROD) ps

logs:
	$(COMPOSE_PROD) logs -f --tail=100
