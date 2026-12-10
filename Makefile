.PHONY: gen gen-proto gen-proto-py gen-openapi gen-openapi-ts gen-certs tidy seed

gen: gen-proto gen-openapi gen-openapi-ts gen-certs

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

gen-openapi-ts:
	cd frontend && npm run gen:api

gen-certs:
	mkdir -p certs
	openssl genrsa -out certs/private.pem 2048
	openssl rsa -in certs/private.pem -pubout -out certs/public.pem

tidy:
	cd backend-go && go mod tidy

seed:
