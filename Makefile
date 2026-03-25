.PHONY: build test vet clean install

BINARY = bin/agen3

build:
	go build -o $(BINARY) .

test:
	go test ./... -v

vet:
	go vet ./...

clean:
	rm -rf bin/

install: build
	cp $(BINARY) $(GOPATH)/bin/agen3 2>/dev/null || cp $(BINARY) ~/go/bin/agen3

run: build
	./$(BINARY)
