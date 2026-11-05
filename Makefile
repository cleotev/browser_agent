export CGO_ENABLED := 0

EXT_PRESENT := $(wildcard extension/package.json)
EXT_STAMP := extension/node_modules/.stamp

.PHONY: build test vet

# Each target installs through a sub-make and runs tsc, so two targets under -j
# would empty node_modules and write dist/ under each other.
.NOTPARALLEL:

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
	go test -tags lbatest ./internal/...
ifneq ($(EXT_PRESENT),)
	@$(MAKE) -s --no-print-directory $(EXT_STAMP)
	cd extension && npm test
else
	@echo "skip: extension/package.json not found, no npm test"
endif

vet:
	go vet ./...
	go vet -tags lbatest ./...

# npm ci empties node_modules first, so a cut-off install leaves no stamp. This
# rule stays below build, because the first target is what a bare make runs. All
# packages are dev packages, so NODE_ENV=production must not drop them.
$(EXT_STAMP): extension/package.json extension/package-lock.json
	cd extension && npm ci --include=dev
	touch $@
