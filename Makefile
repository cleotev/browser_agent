export CGO_ENABLED := 0

EXT_PRESENT := $(wildcard extension/package.json)

.PHONY: build test vet

build:
	go build -o lba ./cmd/lba
ifneq ($(EXT_PRESENT),)
	cd extension && { test -d node_modules || npm ci; } && ./node_modules/.bin/tsc -p .
else
	@echo "skip: extension/package.json not found, no tsc step"
endif

test:
	go test ./...
ifneq ($(EXT_PRESENT),)
	cd extension && { test -d node_modules || npm ci; } && npm test
else
	@echo "skip: extension/package.json not found, no npm test"
endif

vet:
	go vet ./...
