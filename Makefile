.PHONY: build test vet clean install

BINARY = bin/am
COMMIT = $(shell git rev-parse --short HEAD)
LDFLAGS = -ldflags "-X github.com/gngeorgiev/am/internal/version.Commit=$(COMMIT)"

build:
	go build $(LDFLAGS) -o $(BINARY) .

test:
	go test ./... -v

vet:
	go vet ./...

clean:
	rm -rf bin/

install: build
	cp $(BINARY) $(GOPATH)/bin/am 2>/dev/null || cp $(BINARY) ~/go/bin/am

run: build
	./$(BINARY)
