.PHONY: build test vet clean install

BINARY = bin/am

build:
	go build -o $(BINARY) .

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
