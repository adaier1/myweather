VERSION ?= 3.0.0

.PHONY: run test vet build docker-build docker-up docker-down

run:
	go run ./cmd/server

test:
	go test -timeout 90s ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o bin/weather-bigscreen ./cmd/server

docker-build:
	docker build --build-arg VERSION=$(VERSION) -t weather-bigscreen:$(VERSION) -t weather-bigscreen:latest .

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down
