.PHONY: run-api run-worker test race fmt vet compose-up compose-down

run-api:
	cd backend && go run ./cmd/attestd

run-worker:
	cd backend && go run ./cmd/attest-worker

test:
	cd backend && go test ./...

race:
	cd backend && go test -race -count=1 ./...

fmt:
	cd backend && gofmt -l .

vet:
	cd backend && go vet ./...

compose-up:
	docker compose up --build

compose-down:
	docker compose down -v
