
APP_NAME ?= tcpproxy

.PHONY: build
build: clean
	@echo "make build"
	go mod tidy

	go build -o build/$(APP_NAME) -ldflags '-s -w' cmd/main.go

build-linux: clean
	@echo "make build-linux"
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o build/$(APP_NAME) ./cmd/main.go

.PHONY: run
run:
	@echo "make run"
	go run cmd/main.go

.PHONY: xz
xz: build
	@echo "make xz"
	xz build/$(APP_NAME)

clean:
	rm -rf build/*
