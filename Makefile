export CGO_ENABLED := 0

EXT_PRESENT := $(wildcard extension/package.json)
EXT_STAMP := extension/node_modules/.stamp

.PHONY: build test vet

build:
	go build -o lba ./cmd/lba
ifneq ($(EXT_PRESENT),)
	@$(MAKE) -s --no-print-directory $(EXT_STAMP)
	cd extension && ./node_modules/.bin/tsc -p .
else
	@echo "skip: extension/package.json not found, no tsc step"
endif

test:
	go test ./...
ifneq ($(EXT_PRESENT),)
	@$(MAKE) -s --no-print-directory $(EXT_STAMP)
	cd extension && npm test
else
	@echo "skip: extension/package.json not found, no npm test"
endif

vet:
	go vet ./...

# npm ci empties node_modules first, so a cut-off install leaves no stamp. This
# rule stays below build, because the first target is what a bare make runs.
$(EXT_STAMP): extension/package.json extension/package-lock.json
	cd extension && npm ci
	touch $@
