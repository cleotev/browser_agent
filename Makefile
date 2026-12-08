export CGO_ENABLED := 0

EXT_PRESENT := $(wildcard extension/package.json)
EXT_STAMP := extension/node_modules/.stamp

.PHONY: build test vet gate-tools gate-awake gate-preflight gate-lba gate-run-tools \
	acceptance-chrome acceptance-lifecycle investigate-tool investigate investigate-m2 toolsize \
	acceptance-m2 acceptance-m2-lifecycle test-fast acceptance-m22 acceptance-m22-lifecycle \
	investigate-m22 m3-base acceptance-m3-rows acceptance-m3-a acceptance-m3-b acceptance-m3-c \
	investigate-m4 acceptance-m4 acceptance-m4-lifecycle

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
VERSION_VAR := github.com/cleotev/browser_agent/internal/version.Release

# The gate archives of M5 (#481, plan AM2 and AM5): an lbatest build in the archive form of
# S12, one for each version, in $(GATE_BIN)/release/v<version>/. Also lba-next, an lbatest
# build with the next protocol number. These are no release: each has the tag.
gate-archive:
	test/gate/archive.sh "$(GATE_BIN)" "$(VERSION_VAR)" "$(GATE_NEXT_VERSION)" $(GATE_VERSIONS)

# The M5 investigation (#482): the rows K1 to K14 of test/investigate/m5. Until #482 the
# script is a stub with no row. It reads GATE_DRY_RUN as investigate does.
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
