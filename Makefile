.PHONY: test build fmt vet tidy compose-up compose-down

test:
	go test ./...

build:
	mkdir -p bin
	go build -o bin/admin-app ./apps/admin-app/cmd/server
	go build -o bin/payment-app ./apps/payment-app/cmd/server
	go build -o bin/channel-app ./apps/channel-app/cmd/server
	go build -o bin/async-app ./apps/async-app/cmd/server

fmt:
	gofmt -w $$(find apps pkg -name '*.go' -type f)

vet:
	go vet ./...

tidy:
	go mod tidy

compose-up:
	docker compose -f deploy/compose/docker-compose.yml up --build

compose-down:
	docker compose -f deploy/compose/docker-compose.yml down
