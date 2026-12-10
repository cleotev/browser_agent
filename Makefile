export CGO_ENABLED := 0

EXT_PRESENT := $(wildcard extension/package.json)
EXT_STAMP := extension/node_modules/.stamp

.PHONY: build test vet gate-tools gate-awake gate-preflight gate-lba gate-run-tools \
	acceptance-chrome acceptance-lifecycle investigate-tool investigate investigate-m2 toolsize \
	acceptance-m2 acceptance-m2-lifecycle test-fast acceptance-m22 acceptance-m22-lifecycle \
	investigate-m22 m3-base acceptance-m3-rows acceptance-m3-a acceptance-m3-b acceptance-m3-c \
	investigate-m4 acceptance-m4 acceptance-m4-lifecycle \
	release release-archive package public-tree vulncheck check-addresses

# Each target installs through a sub-make and runs tsc, so two targets under -j
# would empty node_modules and write dist/ under each other.
.NOTPARALLEL:

# The version of a build (spec 17.6, S1; #484). The one line of the file VERSION is the
# source. The link step puts it, and the commit, into the two variables of the package
# internal/version, and lba version prints them. A folder with no git tree, or with no
# commit, gives the commit "none". VERSION_VAR is also the stamp variable of the gate
# archives of #481.
VERSION := $(shell cat VERSION 2>/dev/null)
COMMIT := $(shell git rev-parse -q --verify HEAD 2>/dev/null || echo none)
VERSION_VAR := github.com/cleotev/browser_agent/internal/version.Release
COMMIT_VAR := github.com/cleotev/browser_agent/internal/version.Commit
LBA_LDFLAGS := -X $(VERSION_VAR)=$(VERSION) -X $(COMMIT_VAR)=$(COMMIT)
NEED_VERSION = [ -n "$(VERSION)" ] || { echo "VERSION is empty"; exit 1; }

# The stamp step comes before the install: it writes VERSION into the manifest, into
# package.json and package-lock.json, into the default of version.Release, and into the
# line LBA_VERSION= of install.sh, and only when the value differs. So a version change
# runs npm ci one time, then tsc.
build:
	@$(NEED_VERSION)
	go build -ldflags "$(LBA_LDFLAGS)" -o lba ./cmd/lba
ifneq ($(EXT_PRESENT),)
	node extension/scripts/set_version.mjs "$(VERSION)"
	@$(MAKE) -s --no-print-directory $(EXT_STAMP)
	cd extension && ./node_modules/.bin/tsc -p .
else
	@echo "skip: extension/package.json not found, no tsc step"
endif

test:
	go test -count=1 ./...
	go test -count=1 -tags lbatest ./internal/... ./test/gate/... ./test/acceptance/...
ifneq ($(EXT_PRESENT),)
	@$(MAKE) -s --no-print-directory $(EXT_STAMP)
	cd extension && npm test
else
	@echo "skip: extension/package.json not found, no npm test"
endif

# The unit tests of internal/ and of the extension, for the work on one issue (#242). It
# leaves out cmd/lba, test/, and the gate tools, so it does not stand in for test. The
# daemon tests that need a host link have the tag, so internal/ runs with and without it.
# After the install (npm ci empties node_modules), the Go parts run one after the other,
# at the same time as the extension part (#344). With all three parts at the same time,
# extension/test/core.test.ts:720 (#310) failed in 4 of 9 runs. Each part writes its own
# log, and the logs print whole at the end, in the order of the parts, so no lines mix.
# All parts run to the end, and the recipe exits with the status of the first part that
# failed, or 1 if a part did not report. A background job of sh ignores SIGINT, so each
# lane runs in its own process group (set -m), and on INT or TERM the recipe sends TERM to
# both groups before it exits.
FAST_GO := 'go test -count=1 ./internal/...' 'go test -count=1 -tags lbatest ./internal/...'
FAST_EXT :=
ifneq ($(EXT_PRESENT),)
FAST_EXT := 'cd extension && npm test'
endif

test-fast:
ifneq ($(EXT_PRESENT),)
	@$(MAKE) -s --no-print-directory $(EXT_STAMP)
else
	@echo "skip: extension/package.json not found, no npm test"
endif
	@logs=$$(mktemp -d) || exit 1; trap 'rm -rf "$$logs"' EXIT; pids=; \
	stop() { [ -z "$$pids" ] || kill -TERM -- $$pids 2>/dev/null; wait; exit $$1; }; \
	trap 'stop 130' INT; trap 'stop 143' TERM; \
	lane() { \
		id=$$1; shift; n=0; \
		for part in "$$@"; do \
			n=$$((n + 1)); log="$$logs/$$id.$$n"; \
			(echo "$$part"; eval "$$part") > "$$log" 2>&1; s=$$?; \
			[ "$$s" -eq 0 ] || echo "test-fast: $$part failed with status $$s" >> "$$log"; \
			echo "$$s" > "$$log.rc"; \
		done; \
	}; \
	set -m; \
	lane 1 $(FAST_GO) < /dev/null & pids="-$$!"; \
	lane 2 $(FAST_EXT) < /dev/null & pids="$$pids -$$!"; \
	set +m; wait; pids=; \
	rc=0; got=0; set -- $(FAST_GO) $(FAST_EXT); \
	for log in "$$logs"/*.rc; do \
		[ -e "$$log" ] || continue; got=$$((got + 1)); \
		cat "$${log%.rc}"; s=$$(cat "$$log"); \
		[ "$$s" -eq 0 ] || [ "$$rc" -ne 0 ] || rc=$$s; \
	done; \
	if [ "$$got" -ne $$# ]; then \
		echo "test-fast: $$(($$# - got)) of $$# parts did not report"; [ "$$rc" -ne 0 ] || rc=1; \
	fi; \
	exit $$rc

vet:
	go vet ./...
	go vet -tags lbatest ./...

# The release build (spec 17.6, D3 and S12; #484; docs/RELEASE.md, "REL"). It runs on the
# commit of the tag v<VERSION>, with a clean tree. The folder release/ gets four built
# files beside its tracked text files: lba, lba-<VERSION>-darwin-arm64.tar.gz, the
# .sha256 file of the archive, and install.sh, the copy of the script of the repository
# root (#489). make package adds the extension zip (#490). No recipe removes the folder
# itself.
RELEASE_DIR ?= release
RELEASE_ARCHIVE = lba-$(VERSION)-darwin-arm64.tar.gz
RELEASE_FILES = "$(RELEASE_DIR)/lba" "$(RELEASE_DIR)/$(RELEASE_ARCHIVE)" "$(RELEASE_DIR)/$(RELEASE_ARCHIVE).sha256" "$(RELEASE_DIR)/install.sh"
# The toolchain line of go.mod is a minimum. GOTOOLCHAIN with its name forces that one.
GO_TOOLCHAIN := $(shell sed -n 's/^toolchain //p' go.mod 2>/dev/null)
# -buildvcs=false keeps the bytes free of the state of .git, so the build from an export
# of the tag, which has no .git, can give the same bytes.
RELEASE_BUILD = GOOS=darwin GOARCH=arm64 GOTOOLCHAIN=$(GO_TOOLCHAIN) go build -trimpath -buildvcs=false -ldflags "$(LBA_LDFLAGS)"

# Each failed check prints one line and exits 1, and no built file stays, also when
# release-archive fails. The checks, in their order: go.mod has a toolchain line; the
# tree is clean; the tag v<VERSION> is at HEAD; the stamped files hold VERSION; build A
# in the checkout and
# build B from an export of the tag with an empty build cache give the same bytes;
# go version -m shows the release flags, the toolchain, and no -tags line, and the
# program does not hold the name LBA_TEST_ROOT, which only a build with the tag lbatest
# holds; lba version prints VERSION and the commit. Then release-archive makes the
# archive, checks its notices, makes its checksum, and copies install.sh, whose line
# LBA_VERSION= the check of the stamped files read. The line with $(MAKE) stands alone:
# make -n runs each line that names $(MAKE).
release:
	@$(NEED_VERSION)
	@fail() { echo "make release: $$1"; rm -f $(RELEASE_FILES); exit 1; }; \
	rm -f $(RELEASE_FILES); \
	[ -n "$(GO_TOOLCHAIN)" ] || fail "go.mod has no toolchain line"; \
	changed=$$(git status --porcelain) || fail "git status failed"; \
	[ -z "$$changed" ] || fail "the tree is not clean (git status --porcelain)"; \
	[ "$$(git rev-parse -q --verify 'refs/tags/v$(VERSION)^{commit}')" = "$(COMMIT)" ] || fail "the tag v$(VERSION) is not at HEAD"; \
	differ=$$(node extension/scripts/set_version.mjs --check "$(VERSION)" 2>&1) || fail "the stamped files do not hold $(VERSION): $$(echo $$differ)"; \
	tmp=$$(mktemp -d) || exit 1; trap 'rm -rf "$$tmp"' EXIT; \
	mkdir -p "$(RELEASE_DIR)" "$$tmp/src" || fail "cannot make the folders"; \
	$(RELEASE_BUILD) -o "$(RELEASE_DIR)/lba" ./cmd/lba || fail "build A failed"; \
	git archive --format=tar -o "$$tmp/src.tar" "v$(VERSION)" && tar -x -C "$$tmp/src" -f "$$tmp/src.tar" || fail "the export of the tag failed"; \
	(cd "$$tmp/src" && GOCACHE="$$tmp/cache" $(RELEASE_BUILD) -o "$$tmp/lba" ./cmd/lba) || fail "build B failed"; \
	cmp -s "$(RELEASE_DIR)/lba" "$$tmp/lba" || fail "the two builds differ"; \
	info=$$(go version -m "$(RELEASE_DIR)/lba") || fail "go version -m failed"; \
	for want in -trimpath=true CGO_ENABLED=0 GOOS=darwin GOARCH=arm64; do \
		echo "$$info" | grep -Eq "^[[:space:]]+build[[:space:]]+$$want\$$" || fail "go version -m has no line $$want"; \
	done; \
	[ "$$(echo "$$info" | sed -n '1s/.*: //p')" = "$(GO_TOOLCHAIN)" ] || fail "the program is not a build of $(GO_TOOLCHAIN)"; \
	if echo "$$info" | grep -q -e -tags; then fail "go version -m has a -tags line"; fi; \
	if grep -aq LBA_TEST_ROOT "$(RELEASE_DIR)/lba"; then fail "the program holds LBA_TEST_ROOT, the mark of the tag lbatest"; fi; \
	printed=$$("$(RELEASE_DIR)/lba" version) || fail "lba version failed"; \
	[ "$$(echo "$$printed" | sed -n 1p)" = "lba $(VERSION)" ] || fail "lba version does not print lba $(VERSION)"; \
	[ "$$(echo "$$printed" | sed -n 2p)" = "commit $(COMMIT)" ] || fail "lba version does not print commit $(COMMIT)"
	@$(MAKE) -s --no-print-directory release-archive || { rm -rf "$(RELEASE_DIR)/pack" $(RELEASE_FILES); exit 1; }
	@cat "$(RELEASE_DIR)/$(RELEASE_ARCHIVE).sha256"

# $(call HAS_NOTICES,<artifact>,<command that writes one member of it>): LICENSE and
# NOTICE of the artifact must be the files of this tree, byte for byte (plan UC18, #490).
# Else the recipe prints one line, removes the artifact, and exits 1.
HAS_NOTICES = for f in LICENSE NOTICE; do $(2) "$(1)" $$f 2>/dev/null | cmp -s - $$f || \
	{ echo "make $@: $(1) has no $$f of this tree"; rm -f "$(1)"; exit 1; }; done

# The files of spec 17.6, S12. Fixed times, owners, and modes, and no gzip time, so two
# runs give the same bytes. The archive must hold the notices of this tree.
release-archive:
	@$(NEED_VERSION)
	rm -rf "$(RELEASE_DIR)/pack"
	mkdir -p "$(RELEASE_DIR)/pack"
	cp "$(RELEASE_DIR)/lba" LICENSE NOTICE "$(RELEASE_DIR)/pack/"
	chmod 755 "$(RELEASE_DIR)/pack/lba"
	chmod 644 "$(RELEASE_DIR)/pack/LICENSE" "$(RELEASE_DIR)/pack/NOTICE"
	cd "$(RELEASE_DIR)/pack" && TZ=UTC touch -t 198001010000 lba LICENSE NOTICE
	cd "$(RELEASE_DIR)/pack" && COPYFILE_DISABLE=1 tar --no-mac-metadata --no-xattrs \
		--uid 0 --gid 0 --uname root --gname wheel --options 'gzip:!timestamp' \
		-czf "../$(RELEASE_ARCHIVE)" lba LICENSE NOTICE
	@$(call HAS_NOTICES,$(RELEASE_DIR)/$(RELEASE_ARCHIVE),tar -xOzf)
	cd "$(RELEASE_DIR)" && shasum -a 256 "$(RELEASE_ARCHIVE)" > "$(RELEASE_ARCHIVE).sha256"
	cp install.sh "$(RELEASE_DIR)/install.sh"
	rm -rf "$(RELEASE_DIR)/pack"

# The extension zip (spec 17.6, S14 and "Extension package"; plan AM7 as AM67 has it;
# #490): a release asset of S12, and the route of "load unpacked". Its manifest is the
# file of extension/, byte for byte, with its key, so an unpacked copy has the extension
# ID that the registration file accepts (AM66). dist/ goes first, because tsc leaves the
# files of modules that are gone. The stage folder gets fixed modes (0644 for a file, also
# one with an execute bit in the tree, 0755 for a folder) and times, and zip gets a sorted
# list with no hidden file, -X (no extra field), and -D (no folder entry), so two runs give
# the same bytes. A failed step, the build too, prints one line, and no zip and no stage
# folder stay. The line with $(MAKE) stands alone, as in release. Gate step REL runs this
# target in the public tree, so beside make build it reads only extension/, LICENSE,
# NOTICE, and VERSION.
EXT_ZIP = lba-extension-$(VERSION).zip
# The files and folders of extension/ beside dist/ that Chrome loads. TestMakePackage
# fails when the zip of this list differs from packageFiles of cmd/lba/build_test.go, and
# TestExtensionFilesTracked fails when packageFiles differs from the tracked files of
# extension/ but the sources, the tests, the scripts, and the build files.
PACKAGE_FILES := manifest.json panel.html prompt.html offscreen.html lba.css icon128.png icons

package:
	@$(NEED_VERSION)
	rm -f "$(RELEASE_DIR)/$(EXT_ZIP)"
	rm -rf extension/dist
	@$(MAKE) --no-print-directory build || { echo "make package: the build failed"; exit 1; }
	@fail() { echo "make package: $$1"; rm -f "$(RELEASE_DIR)/$(EXT_ZIP)"; exit 1; }; \
	tmp=$$(mktemp -d) || fail "cannot make the temp folder"; trap 'rm -rf "$$tmp"' EXIT; \
	mkdir -p "$(RELEASE_DIR)" "$$tmp/ext" || fail "cannot make the folders"; \
	zip=$$(cd "$(RELEASE_DIR)" && pwd -P)/$(EXT_ZIP) || fail "cannot read the folder $(RELEASE_DIR)"; \
	(cd extension && cp -R $(PACKAGE_FILES) dist "$$tmp/ext/") && cp LICENSE NOTICE "$$tmp/ext/" || \
		fail "cannot copy the files of the zip"; \
	(cd "$$tmp/ext" && find . -type d -exec chmod 755 {} + && find . -type f -exec chmod 644 {} + && \
		TZ=UTC find . -exec touch -t 198001010000 {} + && \
		find . -type f ! -name '.*' | LC_ALL=C sort | TZ=UTC zip -X -D -q "$$zip" -@) || fail "zip failed"; \
	$(call HAS_NOTICES,$(RELEASE_DIR)/$(EXT_ZIP),unzip -p)
	@echo "$(RELEASE_DIR)/$(EXT_ZIP)"

# The public tree (plan AM37 and AM48; docs/RELEASE.md, "The public tree"). It writes the
# tracked files of HEAD with no private path into PUBLIC_DIR, a folder outside the
# repository. It reads HEAD and not the work tree, also for release/private.txt, so a
# change with no commit does not go out. The private paths leave the export before the
# first write, so no private path is in PUBLIC_DIR at any time. Each line of
# release/private.txt becomes one pattern for the paths of the export: a line that ends
# with / is a folder, and a * is each run of characters with no /. The target removes
# each file of PUBLIC_DIR but .git, so it refuses a folder that has files and no .git. It
# makes no commit and no tag, and it does not change .git of PUBLIC_DIR. The part of
# PUBLIC_DIR that does not exist yet is not resolved, so a .. in that part is refused: the
# checks would read another folder than the one that mkdir makes.
# With DOCS_ONLY=1 it removes and writes only the names of PUBLIC_DOCS, for a document
# commit, and only when VERSION of HEAD equals VERSION of PUBLIC_DIR. Another value of
# DOCS_ONLY is refused, so a wrong value does not write the whole tree.
PUBLIC_DOCS := README.md SECURITY.md CHANGELOG.md docs/user

public-tree:
	@fail() { echo "make public-tree: $$1"; exit 1; }; \
	[ -n "$(PUBLIC_DIR)" ] || fail "give PUBLIC_DIR=<dir>, a folder outside the repository"; \
	root=$$(pwd -P); d="$(PUBLIC_DIR)"; rest=; \
	case "$(DOCS_ONLY)" in ""|1) ;; *) fail "DOCS_ONLY takes only the value 1";; esac; \
	while [ ! -d "$$d" ]; do rest="/$$(basename "$$d")$$rest"; d=$$(dirname "$$d"); done; \
	case "$$rest/" in */../*) fail "PUBLIC_DIR has .. below a folder that does not exist: give the path with no ..";; esac; \
	dir="$$(cd "$$d" && pwd -P)$$rest"; \
	[ "$$dir" != / ] || fail "PUBLIC_DIR is the root folder"; \
	case "$$dir/" in "$$root"/*) fail "PUBLIC_DIR is the repository or a folder in it";; esac; \
	case "$$root/" in "$$dir"/*) fail "the repository is in PUBLIC_DIR";; esac; \
	if [ "$(DOCS_ONLY)" = 1 ]; then \
		[ -f "$$dir/VERSION" ] && [ "$$(git show HEAD:VERSION)" = "$$(cat "$$dir/VERSION")" ] || \
			fail "VERSION of HEAD differs from VERSION of PUBLIC_DIR: a document commit names no new version"; \
	elif [ -d "$$dir" ] && [ -n "$$(ls -A "$$dir")" ] && [ ! -e "$$dir/.git" ]; then \
		fail "PUBLIC_DIR has files and no .git: give a new folder, or a clone of the public repository"; \
	fi; \
	tmp=$$(mktemp -d) || exit 1; trap 'rm -rf "$$tmp"' EXIT; mkdir "$$tmp/tree" || exit 1; \
	git archive --format=tar -o "$$tmp/head.tar" HEAD && tar -x -C "$$tmp/tree" -f "$$tmp/head.tar" || fail "the export of HEAD failed"; \
	[ -f "$$tmp/tree/release/private.txt" ] || fail "HEAD has no release/private.txt"; \
	grep -v -e '^#' -e '^$$' "$$tmp/tree/release/private.txt" > "$$tmp/lines"; \
	[ -s "$$tmp/lines" ] || fail "release/private.txt of HEAD names no path"; \
	if grep -q -v -E '^[A-Za-z0-9._/*-]+$$' "$$tmp/lines"; then \
		fail "release/private.txt has a line with a character that is no letter, no digit, and none of . _ / * -"; \
	fi; \
	sed -e 's/\./\\./g' -e 's/\*/[^\/]*/g' -e 's/^/^/' -e '/\/$$/!s/$$/$$/' "$$tmp/lines" > "$$tmp/patterns"; \
	(cd "$$tmp/tree" && find . \( -type f -o -type l \) | sed 's/^\.\///' | grep -E -f "$$tmp/patterns" | \
		while IFS= read -r f; do rm -f "./$$f" || exit 1; done) || fail "cannot remove a private path"; \
	find "$$tmp/tree" -mindepth 1 -depth -type d -empty -delete; \
	mkdir -p "$$dir" || fail "cannot make PUBLIC_DIR"; \
	if [ "$(DOCS_ONLY)" = 1 ]; then \
		for name in $(PUBLIC_DOCS); do \
			rm -rf "$$dir/$$name" || fail "cannot remove $$name of PUBLIC_DIR"; \
			[ -e "$$tmp/tree/$$name" ] || continue; \
			mkdir -p "$$(dirname "$$dir/$$name")" && cp -R "$$tmp/tree/$$name" "$$dir/$$name" || fail "cannot write $$name"; \
		done; \
	else \
		find "$$dir" -mindepth 1 -maxdepth 1 ! -name .git -exec rm -rf {} + || fail "cannot empty PUBLIC_DIR"; \
		(cd "$$tmp/tree" && tar -cf - .) | (cd "$$dir" && tar -xf -) || fail "cannot write PUBLIC_DIR"; \
	fi

# The pin of govulncheck. The run sends module names to vuln.go.dev, so it is no part of
# test or test-fast. Gate step REL runs it on the release commit (plan AM43).
GOVULNCHECK_VERSION := v1.10.0

vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./cmd/lba

# The fixed addresses of the shipped build are the lines of release/addresses.txt, and
# TestFixedAddresses ties the file to the shipped files (plan AM38; #515). The target
# opens each line with curl and fails at the first one that is not 200. It opens network
# connections to github.com, so it is no part of test or test-fast. Gate step PUB runs it
# after the push and before the release is made, and each later release runs it too
# (docs/RELEASE.md). Before PUB the repository is private, so it fails at the first line.
check-addresses:
	@while read -r a || [ -n "$$a" ]; do \
	  code=$$(/usr/bin/curl -fsI --max-time 30 -o /dev/null -w '%{http_code}' "$$a"); \
	  [ "$$code" = 200 ] || { echo "check-addresses: $$code $$a"; exit 1; }; \
	done < release/addresses.txt

# The gate tools of spec 17.1 are test programs, so they stay out of build.
GATE_BIN ?= $(CURDIR)/test/gate/bin

gate-tools:
	mkdir -p "$(GATE_BIN)"
	swiftc -O -o "$(GATE_BIN)/uidrive" test/gate/uidrive/main.swift
	go build -tags lbatest -o "$(GATE_BIN)/scratch" ./test/gate/scratch/cmd/scratch
	go build -tags lbatest -o "$(GATE_BIN)/gaterun" ./test/gate/gaterun
	go build -tags lbatest -o "$(GATE_BIN)/auditcount" ./test/gate/auditcount/cmd/auditcount
	go build -tags lbatest -o "$(GATE_BIN)/clientrun" ./test/gate/clientrun

# Each live gate target holds the display awake until this make ends, so the screen does
# not lock in the run (issue 91). A target runs its recipe once for each make, so one
# hold covers the builds and the run. The pid of make is the parent of the recipe shell.
# A dry run holds too: the hold ends with make, and acceptance-chrome has no dry run.
# test/gate/README.md, "Display hold", has the rest.
gate-awake:
	@test/gate/awake.sh "$$PPID"

gate-preflight: gate-awake gate-tools
	"$(GATE_BIN)/scratch" preflight

# The lba of a gate needs the tag: a build with no tag reaches the real Chrome, and
# investigate refuses one.
gate-lba:
	mkdir -p "$(GATE_BIN)"
	go build -tags lbatest -o "$(GATE_BIN)/lba" ./cmd/lba

# The verdict tools of the M2.1 chain scripts are in test/acceptance/m2/cmd, one for
# each claim. A chain script builds nothing, so each tool must be in M1_BIN.
gate-run-tools: build gate-tools gate-lba
	go build -o "$(GATE_BIN)/" ./test/probe ./test/server
	go build -o "$(GATE_BIN)/" ./test/acceptance/m2/cmd/...

# G1. It starts a scratch Chrome, so it is not part of test. Run gate-preflight first.
acceptance-chrome: gate-awake gate-run-tools
	M1_BIN="$(GATE_BIN)" test/acceptance/m1_chrome.sh

# G3 of spec 17.1: the fake side, then the live script. GATE_DRY_RUN=1 makes the
# script start nothing. Both always run, so a red test row cannot hide the script. No
# line that holds both may name $(MAKE): make -n would run that line.
acceptance-lifecycle: gate-awake gate-tools
	@$(MAKE) -s --no-print-directory $(EXT_STAMP)
	@rc=0; \
	go test -count=1 -timeout 8m -tags lbatest ./test/acceptance/ -run TestLifecycle || rc=1; \
	GATE_BIN="$(GATE_BIN)" bash test/acceptance/m1_lifecycle.sh $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run) || rc=1; \
	exit $$rc

investigate-tool:
	mkdir -p "$(GATE_BIN)"
	go build -o "$(GATE_BIN)/investigate" ./test/investigate

# G2. It starts scratch Chromes, so it is not part of test. The preflight comes first
# after the hold, so it fails before npm ci, and .NOTPARALLEL keeps that order under -j.
# A dry preflight must not lead to a real run, so this reads GATE_DRY_RUN as scratch
# does.
investigate: gate-awake gate-preflight gate-run-tools investigate-tool
	M1_BIN="$(GATE_BIN)" test/investigate/run.sh $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# The M2.1 investigation of spec 17.3 (#123). It starts scratch Chromes, so it is not part
# of test. It reads GATE_DRY_RUN as investigate does, so a dry preflight never leads to a
# real run.
investigate-m2: gate-awake gate-preflight gate-run-tools
	M1_BIN="$(GATE_BIN)" test/investigate/m2/run.sh $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# The M2.2 investigation of #244: the rows J1 to J12 of test/investigate/m22, on scratch
# Chromes. It is not part of test. It reads GATE_DRY_RUN as investigate does, so a dry
# preflight never leads to a real run.
investigate-m22: gate-awake gate-preflight gate-run-tools
	M1_BIN="$(GATE_BIN)" test/investigate/m22/run.sh $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# G1 of M2.1 (#146): the rows of m2_chrome.sh, then the chain scripts CC1, CC2, CC3, and
# CC6. It starts scratch Chromes, so it is not part of test. The preflight comes first
# after the hold. Row UC32 runs investigate toolsize. It reads GATE_DRY_RUN as investigate
# does, so a dry preflight never leads to a real run.
acceptance-m2: gate-awake gate-preflight gate-run-tools investigate-tool
	M1_BIN="$(GATE_BIN)" test/acceptance/m2_chrome.sh $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# G2 of M2.1 (#146), after G1: the rows of m2_lifecycle.sh, then the chain scripts CC4,
# CC5, and CC7. It starts scratch Chromes, so it is not part of test.
acceptance-m2-lifecycle: gate-awake gate-run-tools
	M1_BIN="$(GATE_BIN)" test/acceptance/m2_lifecycle.sh $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# G1 of M2.2 (#242): gaterun runs the rows of step g1 from the table folder
# test/acceptance/m22/rows. It starts scratch Chromes, so it is not part of test. The
# preflight comes first after the hold. It reads GATE_DRY_RUN as investigate does, so a dry
# preflight never leads to a real run.
acceptance-m22: gate-awake gate-preflight gate-run-tools
	"$(GATE_BIN)/gaterun" run --table test/acceptance/m22/rows --step g1 --bin "$(GATE_BIN)" $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# G2 of M2.2 (#242), after G1: the rows of step g2 from the same folder. It starts scratch
# Chromes, so it is not part of test.
acceptance-m22-lifecycle: gate-awake gate-run-tools
	"$(GATE_BIN)/gaterun" run --table test/acceptance/m22/rows --step g2 --bin "$(GATE_BIN)" $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# The rows of M3 with no model (the reference rows of T8, the baseline rows of T23 and
# of the harder set, and the value rows), on scratch Chromes. It is not part of test.
# The targets of G-A and G-B run it first.
acceptance-m3-rows: gate-awake gate-preflight gate-run-tools
	"$(GATE_BIN)/gaterun" run --table test/acceptance/m3/rows --step g1 --bin "$(GATE_BIN)" --record M3-rows.md --evidence m3-rows $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# G-A of M3 (#357): clientrun runs T8 and then T9 through each cell of
# test/acceptance/m3/cells.json, on a scratch Chrome. It starts real clients and
# models, so it is not part of test. The rows of acceptance-m3-rows run first, so a
# failed row stops it before a model run starts. Both grids always run, so a red T8
# grid cannot hide T9. No line that holds both may name $(MAKE): make -n would run that
# line. The pass rule of the step reads the list files and the records, not this exit
# code (test/acceptance/M3.md). A Ctrl-C reaches clientrun too, which cleans up and then
# ends by the same signal (#439). The traps end the recipe after the grid that got the
# signal, also with an older clientrun that exits 1, so T9 does not start. A status
# above 128 ends it too: a signal sent to clientrun alone never reaches the traps.
acceptance-m3-a: gate-awake gate-preflight gate-run-tools acceptance-m3-rows
	@rc=0; trap 'exit 130' INT; trap 'exit 143' TERM; \
	"$(GATE_BIN)/clientrun" grid --test T8 --bin "$(GATE_BIN)" $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run) || { s=$$?; [ $$s -gt 128 ] && exit $$s; rc=1; }; \
	"$(GATE_BIN)/clientrun" grid --test T9 --bin "$(GATE_BIN)" $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run) || rc=1; \
	exit $$rc

# G-B of M3 (#364): T23, the harder set, T25, and the retry task in the cells, on a scratch
# Chrome. It starts clients and models, so it is not part of test. It runs on the remote
# Mac (plan D13). The rows with no model run first. All four grids always run, so a red
# grid cannot hide the next one. The cell table has no key that limits a test to a
# client, so the RETRY grid names the two Hermes cells (#361). The pass rule of the step
# reads the list files and the records, not this exit code (test/acceptance/M3.md).
# A Ctrl-C reaches clientrun too, which cleans up and then ends by the same signal
# (#439). The traps end the loop after the grid that got the signal, also with an older
# clientrun that exits 1. A status above 128 ends it too: a signal sent to clientrun alone
# never reaches the traps.
acceptance-m3-b: gate-awake gate-preflight gate-run-tools acceptance-m3-rows
	@rc=0; trap 'exit 130' INT; trap 'exit 143' TERM; dry='$(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)'; \
	for t in T23 HARD T25 RETRY; do \
	  cells=''; if [ $$t = RETRY ]; then cells='--cell hermes-inkling --cell hermes-sonnet'; fi; \
	  "$(GATE_BIN)/clientrun" grid --test $$t $$cells --bin "$(GATE_BIN)" $$dry || { s=$$?; [ $$s -gt 128 ] && exit $$s; rc=1; }; \
	done; exit $$rc

# G-C of M3 (#368): T8 in the real profile, 1 run for each cell, with the release build. The
# person is at the computer and answers the site prompt by hand. It starts no scratch tool,
# so it has no gate-preflight. The lba of the clients is ./lba of build, with no tag. The
# tagged lba of gate-lba and probe are for the tools/list helper only, in a temporary root,
# and no client config names them. M3C_TASKS holds the tasks of the decision
# real_profile_tasks of #368. GATE_DRY_RUN=1 starts no Chrome, no client, and no server.
M3C_TASKS ?= t8-list t8-table t8-form t8-search t8-links

acceptance-m3-c: gate-awake build gate-lba
	mkdir -p "$(GATE_BIN)"
	go build -o "$(GATE_BIN)/" ./test/probe ./test/server
	go build -tags lbatest -o "$(GATE_BIN)/clientrun" ./test/gate/clientrun
	"$(GATE_BIN)/clientrun" grid --test T8 --real-profile --runs 1 $(foreach t,$(M3C_TASKS),--task $(t)) --bin "$(GATE_BIN)" $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# The M4 investigation (#400): the rows J1 to J11 of test/investigate/m4, on scratch
# Chromes. It is not part of test. test/investigate/m4/README.md has the rows. It reads
# GATE_DRY_RUN as investigate does, so a dry preflight never leads to a real run.
investigate-m4: gate-awake gate-preflight gate-run-tools
	M1_BIN="$(GATE_BIN)" test/investigate/m4/run.sh $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# G1 of M4 (#399): gaterun runs the rows of step g1 of test/acceptance/m4/rows. It starts
# scratch Chromes, so it is not part of test. The preflight comes first after the hold.
acceptance-m4: gate-awake gate-preflight gate-run-tools
	"$(GATE_BIN)/gaterun" run --table test/acceptance/m4/rows --step g1 --bin "$(GATE_BIN)" --record M4.md --evidence m4 $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# G2 of M4, after G1: the rows of step g2 of the same folder. It starts scratch Chromes,
# so it is not part of test.
acceptance-m4-lifecycle: gate-awake gate-run-tools
	"$(GATE_BIN)/gaterun" run --table test/acceptance/m4/rows --step g2 --bin "$(GATE_BIN)" --record M4.md --evidence m4 $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

.PHONY: gate-archive investigate-m5 acceptance-m5 acceptance-m5-lifecycle

# GATE_NEXT_VERSION must equal nextRelease of test/gate/gaterun/tapcopy.go, the version
# of the copy ext-next.
GATE_VERSIONS ?= 0.5.0 0.5.1
GATE_NEXT_VERSION ?= 0.6.0

# The gate archives of M5 (#481, plan AM2 and AM5): an lbatest build in the archive form of
# S12, one for each version, in $(GATE_BIN)/release/v<version>/. Also lba-next, an lbatest
# build with the next protocol number. These are no release: each has the tag.
gate-archive:
	test/gate/archive.sh "$(GATE_BIN)" "$(VERSION_VAR)" "$(GATE_NEXT_VERSION)" $(GATE_VERSIONS)

# The M5 investigation (#482): the rows K1 to K14 of test/investigate/m5, on scratch
# Chromes. It starts Chrome, so it is not part of test. It reads GATE_DRY_RUN as
# investigate does.
investigate-m5: gate-awake gate-preflight gate-run-tools gate-archive
	M1_BIN="$(GATE_BIN)" test/investigate/m5/run.sh $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# G1 of M5 (#481): gaterun runs the g1 rows of test/acceptance/m5/rows. It starts scratch
# Chromes, so it is not part of test. The preflight comes first after the hold.
acceptance-m5: gate-awake gate-preflight gate-run-tools gate-archive
	"$(GATE_BIN)/gaterun" run --table test/acceptance/m5/rows --step g1 --bin "$(GATE_BIN)" --record M5.md --evidence m5 $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# G2 of M5, after G1: the g2 rows of the same folder. It starts scratch Chromes, so it is
# not part of test.
acceptance-m5-lifecycle: gate-awake gate-run-tools gate-archive
	"$(GATE_BIN)/gaterun" run --table test/acceptance/m5/rows --step g2 --bin "$(GATE_BIN)" --record M5.md --evidence m5 $(if $(filter 1,$(GATE_DRY_RUN)),--dry-run)

# No Chrome and no swiftc.
toolsize: investigate-tool gate-lba
	go build -o "$(GATE_BIN)/probe" ./test/probe
	"$(GATE_BIN)/investigate" toolsize --lba "$(GATE_BIN)/lba" --probe "$(GATE_BIN)/probe"

# The base check of M3 (plan D27). No Chrome and no swiftc.
m3-base: investigate-tool gate-lba
	go build -o "$(GATE_BIN)/probe" ./test/probe
	go build -tags lbatest -o "$(GATE_BIN)/gaterun" ./test/gate/gaterun
	go build -tags lbatest -o "$(GATE_BIN)/m3base" ./test/gate/m3base
	"$(GATE_BIN)/m3base" --bin "$(GATE_BIN)"

# npm ci empties node_modules first, so a cut-off install leaves no stamp. This
# rule stays below build, because the first target is what a bare make runs. All
# packages are dev packages, so NODE_ENV=production must not drop them.
$(EXT_STAMP): extension/package.json extension/package-lock.json
	cd extension && npm ci --include=dev
	touch $@
