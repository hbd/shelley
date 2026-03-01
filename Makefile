BINARY  := jk
PKG     := ./cmd/jk

.PHONY: build install setup clean vet test test-go test-wrapper

build:
	go build -o $(BINARY) $(PKG)

install:
	go install $(PKG)

setup: install
	@case "$$SHELL" in \
		*/bash) RCFILE="$$HOME/.bashrc" ;; \
		*)      RCFILE="$$HOME/.zshrc" ;; \
	esac; \
	if grep -q 'jk --init' "$$RCFILE" 2>/dev/null; then \
		echo "already configured in $$RCFILE"; \
	else \
		printf '\n# shelley (jk)\neval "$$(jk --init)"\n' >> "$$RCFILE"; \
		echo "added to $$RCFILE"; \
	fi; \
	echo "run: source $$RCFILE"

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
