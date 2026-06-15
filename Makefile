.PHONY: build test vet clean install

BINARY = bin/am
COMMIT = $(shell git rev-parse --short HEAD)
LDFLAGS = -ldflags "-X github.com/gngeorgiev/am/internal/version.Commit=$(COMMIT)"
INSTALL_DIR = $(if $(GOPATH),$(GOPATH),$(HOME)/go)/bin

build:
	go build $(LDFLAGS) -o $(BINARY) .

test:
	go test ./... -v

vet:
	go vet ./...

clean:
	rm -rf bin/

install: build
	mkdir -p $(INSTALL_DIR)
	install -m 0755 $(BINARY) $(INSTALL_DIR)/am.tmp
	mv $(INSTALL_DIR)/am.tmp $(INSTALL_DIR)/am

run: build
	./$(BINARY)
