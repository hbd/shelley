BINARY  := jk
PKG     := ./cmd/jk

.PHONY: build install clean vet

build:
	go build -o $(BINARY) $(PKG)

install:
	go install $(PKG)

vet:
	go vet ./...

clean:
	rm -f $(BINARY)
