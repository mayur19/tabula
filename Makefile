# Tabula build targets. The engine needs only the Go standard library;
# the canvas needs Node and TypeScript (`npm install` in web/ once).

GO     ?= go
BIN    ?= bin
ROWS   ?= 100000

.PHONY: all build test vet fmt fmt-check check conformance conformance-v conformance-json \
        bench bench-small gen web serve clean

all: check

build:
	$(GO) build -o $(BIN)/tabula ./cmd/tabula
	$(GO) build -o $(BIN)/tabgen ./cmd/tabgen
	$(GO) build -o $(BIN)/tabconform ./cmd/tabconform
	$(GO) build -o $(BIN)/tabbench ./cmd/tabbench

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w cmd internal

fmt-check:
	@out=$$(gofmt -l cmd internal); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

check: fmt-check vet test

conformance:
	$(GO) run ./cmd/tabconform

conformance-v:
	$(GO) run ./cmd/tabconform -v

conformance-json:
	$(GO) run ./cmd/tabconform -json

bench:
	$(GO) run ./cmd/tabbench

bench-small:
	$(GO) run ./cmd/tabbench -rows 1000000 -runs 3

gen:
	$(GO) run ./cmd/tabgen -rows $(ROWS) -out data/retail

web:
	cd web && npm install && npm run build

serve: web
	$(GO) run ./cmd/tabula serve -model tests/conformance/mini/model.json

clean:
	rm -rf $(BIN) data web/dist
