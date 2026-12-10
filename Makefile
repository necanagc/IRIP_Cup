COMPOSE_PROD := docker compose --env-file .env -f docker-compose.yml -f docker-compose.prod.yml

.PHONY: gen gen-proto gen-proto-py gen-openapi gen-certs tidy seed deploy backup-db ps logs

gen: gen-proto gen-openapi gen-certs

gen-proto:
	protoc --proto_path=contracts/proto \
		--go_out=backend-go/internal/gen --go_opt=module=backend-go/internal/gen \
		--go-grpc_out=backend-go/internal/gen --go-grpc_opt=module=backend-go/internal/gen \
		contracts/proto/ml.proto

gen-proto-py:
	mkdir -p backend-python/app/gen
	python3 -m grpc_tools.protoc -I contracts/proto \
		--python_out=backend-python/app/gen \
		--grpc_python_out=backend-python/app/gen \
		contracts/proto/ml.proto

gen-openapi:
	oapi-codegen -config contracts/openapi/oapi-codegen.yaml contracts/openapi/openapi.yaml

gen-certs:
	mkdir -p certs
	openssl genrsa -out certs/private.pem 2048
	openssl rsa -in certs/private.pem -pubout -out certs/public.pem
	chmod 600 certs/private.pem
	chmod 644 certs/public.pem

tidy:
	cd backend-go && go mod tidy

seed:

deploy:
	bash scripts/deploy.sh

backup-db:
	mkdir -p backups
	docker exec gostcontrol_db sh -c 'pg_dump -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"' | gzip > backups/gostcontrol_$$(date +%Y%m%d_%H%M%S).sql.gz

ps:
	$(COMPOSE_PROD) ps

logs:
	$(COMPOSE_PROD) logs -f --tail=100
