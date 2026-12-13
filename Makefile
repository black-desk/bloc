BINARY := bloc

.PHONY: build test clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o $(BINARY) .

test:
	go test -v ./...

clean:
	rm -f $(BINARY)
