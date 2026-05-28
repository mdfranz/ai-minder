BINARY_NAME=gcp-ai

.PHONY: all build install test clean fmt lint

all: build

build:
	go build -o $(BINARY_NAME) main.go

install: build
	mkdir -p ~/bin
	install -m 755 $(BINARY_NAME) ~/bin/$(BINARY_NAME)

test:
	go test ./...

clean:
	rm -f $(BINARY_NAME)

fmt:
	go fmt ./...

lint:
	go vet ./...
