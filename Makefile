BINARY  := jk
PKG     := ./cmd/jk

.PHONY: build install clean vet test test-go test-wrapper

build:
	go build -o $(BINARY) $(PKG)

install:
	go install $(PKG)

test: test-go test-wrapper

test-go:
	go test ./...

test-wrapper:
	@zsh test/test_wrapper.zsh; rc=$$?; \
	cat .testrun/results.txt 2>/dev/null; exit $$rc

vet:
	go vet ./...

clean:
	rm -f $(BINARY)
