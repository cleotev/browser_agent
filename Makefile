export CGO_ENABLED := 0

EXT_PRESENT := $(wildcard extension/package.json)
EXT_DEPS := cd extension && { test -d node_modules || npm ci; }

.PHONY: build test vet

build:
	go build -o lba ./cmd/lba
ifneq ($(EXT_PRESENT),)
	$(EXT_DEPS) && ./node_modules/.bin/tsc -p .
else
	@echo "skip: extension/package.json not found, no tsc step"
endif

test:
	go test ./...
	go test -tags lbatest ./internal/...
ifneq ($(EXT_PRESENT),)
	$(EXT_DEPS) && npm test
else
	@echo "skip: extension/package.json not found, no npm test"
endif

vet:
	go vet ./...
	go vet -tags lbatest ./internal/...
