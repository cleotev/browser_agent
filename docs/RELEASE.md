# Release

This file is for the author of LBA. It gives the steps of a release: the version, the release build, the public tree, the gate steps REL and PUB, a later release, and what to do after a release. `docs/DEV_SETUP.md` has the setup of a development copy.

The rules of each release:

- A pushed tag never moves. A published asset is never replaced.
- A code repair after a tag is a new patch version. It goes through the steps of the part "A later release".
- The branch `main` of the public repository changes only by a release commit or by a document commit ("The public tree"). So the public `main` never names a version that has no release.
- Each gate step writes its record in `test/acceptance/M5.md`.
- M5 has no CI. The gates and `make release` run on the computer of the author.

The words of this file:

- The private repository is `cleotev/browser_agent-dev`. All work is there. Until gate step PUB it has the name `cleotev/browser_agent`.
- The public repository is `cleotev/browser_agent`. Gate step PUB makes it. It has one commit for each release, and document commits between them.
- The release commit is the commit of the private repository that a release is made from.
- The public commit is the one commit `LBA <VERSION>` that a release adds to the public repository.

## Before a release

1. Set the version. Write the new version, `MAJOR.MINOR.PATCH`, as the one line of the file `VERSION`. The program and the extension have this one version.
2. Run `make build`. Its stamp step, `extension/scripts/set_version.mjs`, writes the version into `extension/manifest.json`, `extension/package.json`, `extension/package-lock.json`, the default of `version.Release` in `internal/version/version.go`, and the line `LBA_VERSION=` of `install.sh`. Do not edit these lines by hand. `TestVersionFiles`, `TestInstallScript`, and the manifest test of the extension fail when one of them differs from `VERSION`.
3. Write the entry of the version in `CHANGELOG.md`: the heading `## <VERSION> - <date of the release>`, and one list of what the release holds. A release that fixes a security problem has the line `Security release.` as the first line of its entry.
4. Commit.
5. The gate steps G1, G2, IMG, G3, and SIZE pass on that commit.
6. Set the tested versions. Each release sets the tested versions from its gate record: after the gates, write the Chrome version and the macOS version of the G1 record into `docs/user/SUPPORT.md`. That commit changes this one document only, and it is the release commit. So the gates run on the commit before it, and the release commit differs from that commit only in `docs/user/SUPPORT.md`. Each later release has the same order.
7. Run the vulnerability check on the release commit:

   ```sh
   make vulncheck
   ```

   It runs `govulncheck` at the version that the `Makefile` pins, on `./cmd/lba`. The run sends module names to `vuln.go.dev`, so it is no part of `make test`. Put its output in the REL record. A vulnerability that the program reaches fails the step and goes to the person.
8. Check the toolchain. Compare the `toolchain` line of `go.mod` with the list of Go releases (`https://go.dev/dl/`), and record that it is the newest patch of its minor version. If it is not, change the line and start again at step 4.
9. Record that the built extension holds no npm package: each package of `extension/package.json` is a development package. So the extension needs no such check.

## The public tree

The public repository does not get the history of the private repository. It gets a tree: the tracked files of one commit, without the private paths.

**The private paths.** The file `release/private.txt` lists them, with one pattern in each line. A line that ends with `/` is a folder with each file below it. A `*` stands for each run of characters with no `/`. An empty line and a line that starts with `#` do not count. The file holds the research folders (`research/`, `prototypes/`), `SPEC_SUMMARY.html`, and the plan, draft, research, and review documents of `docs/` (`docs/M*_PROJECT_PLAN.md`, `docs/M*_ISSUE_DRAFTS.md`, `docs/M*_RESEARCH_NOTES.md`, `docs/M*_REVIEW_NOTES.md`, `docs/M*_CONTRACT_APPENDIX.md`). The file itself is public. `TestPublicTree` has the same list. It fails when the tree has a private path, when a file of the tree holds the home path of the account that runs the test, and when a tracked path of `docs/` is in neither the private list nor the public list of the test. So a new document of `docs/` needs a decision, public or private, before it can go out. A record of a gate step is public: write `~` in the place of the home folder in each record.

**The target.**

```sh
make public-tree PUBLIC_DIR=<dir>
```

It writes the tracked files of `HEAD` with no private path into `<dir>`. It reads `HEAD` and not the work tree, also for `release/private.txt`, so a change with no commit does not go out. It removes the private paths from its export before it writes into `<dir>`, so no private path is in `<dir>` at any time. It removes each file and folder of `<dir>` but `.git`, so a file that left the repository also leaves the public tree. It makes no commit and no tag, and it does not change `<dir>/.git`. It stops with one line when `PUBLIC_DIR` is empty, when `<dir>` is the repository or a folder in it, when the repository is in `<dir>`, and when `<dir>` has files and no `.git`. The last rule keeps a wrong path from losing its files: give a new folder, or a clone of the public repository. It also stops when the part of `<dir>` that does not exist yet has a `..`, and when `DOCS_ONLY` has a value that is not `1`.

**The steps of gate step REL for the public tree**, after `make vulncheck`:

1. For the first release, make a new folder `<dir>` and run `git init -b main` in it. For each later release, `<dir>` is a new clone of the public repository.
2. `make public-tree PUBLIC_DIR=<dir>`, in the private repository, on the release commit.
3. In `<dir>`: `git add -A`. Then one commit with the message `LBA <VERSION>` and the public author identity that the person gives:

   ```sh
   git -c user.name=<name> -c user.email=<address> commit -m "LBA <VERSION>"
   git tag v<VERSION>
   ```

   The tag is local. Nothing is pushed in REL.
4. The record gets the output of `git -C <dir> log --format='%an <%ae> %cn <%ce>'`. It must show only the public identity.

**The document commit.** A repair of a user document goes to the public `main` with no release:

1. Make a new clone of the public repository.
2. `make public-tree PUBLIC_DIR=<clone> DOCS_ONLY=1`. With `DOCS_ONLY=1` the target removes and writes only `README.md`, `SECURITY.md`, `CHANGELOG.md`, and `docs/user/`, for each of them that `HEAD` has, and each other file of the clone stays as it is. It fails and writes nothing when the file `VERSION` of `HEAD` differs from the file `VERSION` of the clone.
3. In the clone: `git add -A`, one commit with the public author identity, and `git push origin main`. A document commit has no tag.

Make a document commit only from a commit whose `VERSION` is the newest public tag.

**Recorded limits.** The spec and `CLAUDE.md` are public, and they name plan documents and issue numbers that the public repository does not have. After PUB, GitHub no longer sends the old address `cleotev/browser_agent` to the private repository, so PUB changes the links in the open issue bodies of the board, and the person changes the remote of each local clone.

## REL

Gate step REL makes the release assets from the public tree and proves them. It starts no Chrome. Its steps:

1. `make vulncheck`, with the checks of "Before a release", steps 7 to 9.
2. The public tree as one local commit with the local tag `v<VERSION>` ("The public tree", steps 1 to 4).
3. In the public tree `<dir>`: `make test`.
4. Make a new clone of `<dir>`, which also takes the tag: `git clone <dir> <clone>`. In the clone, run `make release` and `make package`.
5. Do step 4 a second time with a second new clone, and compare the checksums of the two runs. They must be equal.
6. The record gets the SHA-256 of each asset, the output of `lba version` of the release folder, and the file list of each archive.

The release is built in a clone of the public tree, so `lba version` of the release prints the public commit.

**What `make release` checks**, in this order. Each failed check prints one line and exits with an error, and no built file stays:

1. The tree is clean: `git status --porcelain` prints nothing.
2. The tag `v<VERSION>` is at `HEAD`.
3. The stamped files hold the version: `node extension/scripts/set_version.mjs --check <VERSION>`.
4. Build A, in the checkout, for `darwin` and `arm64`, with `-trimpath`, `-buildvcs=false`, the stamp of the version and of the commit, and the toolchain of the `toolchain` line of `go.mod`, which `GOTOOLCHAIN` forces.
5. Build B, the same build from an export of the tag in a temporary folder, with an empty build cache.
6. The two builds have the same bytes.
7. The program has no test hook: `go version -m` shows `-trimpath=true`, `CGO_ENABLED=0`, `GOOS=darwin`, `GOARCH=arm64`, and the toolchain, and it shows no `-tags` line. The program does not hold the name `LBA_TEST_ROOT`, which only a build with the tag `lbatest` holds.
8. `lba version` of the built program prints `lba <VERSION>` and `commit <the commit of HEAD>`. `lba version` writes no file. No other mode of a release build runs on the computer of the author: `install.sh`, `lba register`, and `lba uninstall` of a release build would change the real account, so they run only in a guest.
9. `make release-archive` makes the archive, checks that its `LICENSE` and `NOTICE` are the files of the tree, makes its checksum file, copies `install.sh` beside them, and the target prints the checksum line.

**The release folder.** The folder is `release/` in the repository root. Git ignores each file of it but the tracked text files (`release/*.txt`). After `make release` it holds four built files:

- `lba`, the checked program;
- `lba-<VERSION>-darwin-arm64.tar.gz`, the archive. It has three members at its top level, with no folder, in this order: `lba` with the mode 0755, and `LICENSE` and `NOTICE` with the mode 0644. Each has the time 1980-01-01 00:00 UTC, the owner 0 (`root`), and the group 0 (`wheel`), and the gzip header has no time. So two runs give the same bytes;
- `lba-<VERSION>-darwin-arm64.tar.gz.sha256`, the checksum file. It has one line: the 64 hex digits, two spaces, and the archive name with no folder. `shasum -a 256 -c` reads it in the folder;
- `install.sh`, the copy of the install script of the repository root. Its line `LBA_VERSION=` holds `VERSION`, because step 3 checked it.

`make package` adds the extension zip `lba-extension-<VERSION>.zip`, a release asset and the "load unpacked" route of the extension. Its manifest keeps the `key`, so the unpacked copy has the extension ID, and it holds `LICENSE` and `NOTICE`. Two runs give the same bytes (spec 17.6, **Extension package**).

## PUB

Gate step PUB makes the public repository and the release. It cannot be undone. It starts after the gate steps G1, G2, IMG, G3, SIZE, and REL pass, after the security review, and after each finding that the person marks "before the release" is closed.

**The steps of the person:**

1. Give the present repository the name `cleotev/browser_agent-dev`. It stays private, with its history, its branches, its issues, and the boards.
2. Make the new public repository `cleotev/browser_agent` with no content.
3. Turn on private vulnerability reports in the public repository.
4. Set its description to the first sentence of `README.md`:

   ```sh
   gh repo edit cleotev/browser_agent --description "<the sentence>"
   ```

5. Change the remote of each local clone to the private repository: `git remote set-url origin <the new address>`.

**Before the word of the person.** The person reads the public tree of REL: the list of its files (`git -C <dir> ls-files`), and a search for the host name of the computer of the author, which is in examples of the spec, in test fixtures, and in the gate records. The search also takes the account name of the author: the gate records of M3 and M4 and one line of the spec name the home folder of the author as a virtual machine mounts it (`/Volumes/My Shared Files/<account>`), and `TestPublicTree` fails on a public file with the path of that share and a name that is not `<account>`, `...`, `stage`, or `out` (#515, step 18), so the search by hand stays for the host name and for each other form of the path. The person rules: keep, or change in the release branch and run REL again. The license reading: also before the push, the person confirms the reading of MPL-2.0 section 3.2 and of Apache-2.0 section 4 for the release zip and for the public tree, or names a reader.

**Then, on the word of the person,** a subagent does each other step, in this order:

6. In the public tree of REL, set the remote to the public repository. Then `git push origin main` and `git push origin v<VERSION>`.
7. `make check-addresses`. It reads each line of `release/addresses.txt` with `curl -fsI`. A line that is not 200 stops the step before the release is made, and a document commit repairs it.
8. Write the changelog entry of the version into a file: the lines of `CHANGELOG.md` below the heading `## <VERSION>`, up to the next `## ` heading. Then make the release, with the entry as its text and with the four assets:

   ```sh
   gh release create v<VERSION> --repo cleotev/browser_agent --notes-file <the file> \
     release/lba-<VERSION>-darwin-arm64.tar.gz \
     release/lba-<VERSION>-darwin-arm64.tar.gz.sha256 \
     release/install.sh \
     release/lba-extension-<VERSION>.zip
   ```

   The command names each asset, because `release/` also holds `lba` and the tracked text files.
9. Get each asset from the public release into a new folder, and compare its SHA-256 with the REL record:

   ```sh
   gh release download v<VERSION> --repo cleotev/browser_agent --dir <tmp>
   shasum -a 256 <tmp>/*
   ```

   A difference stops the step and goes to the person.
10. Change the links in the open issue bodies of the board P15 from `cleotev/browser_agent` to `cleotev/browser_agent-dev`, because GitHub no longer sends the old address to the private repository.
11. Write the record: the public commit, the tag, the SHA-256 values, and the date of the first read of the part "After a release".

All work after PUB continues in the private repository `cleotev/browser_agent-dev`.

## A later release

These are the steps of each release after 0.5.0, in this order. A code repair after a tag follows this part too. A subagent does each step on the word of the person, as in "PUB".

1. The README and the support list name the new version (the answer of the person of 2026-12-09). Update the zip address and the zip name of `README.md`, and each other place of it that names the release, and the version line of `docs/user/SUPPORT.md` ("This list is for LBA <VERSION>.") to the new `VERSION`, and run `make test`: `TestSupportListMatchesTheBuild` fails while one of them has the old version. Do it before the commit of "Before a release", step 4, so that the release commit, the gate steps, and REL have the new lines.
2. The gate steps G1, G2, IMG, G3, SIZE, and REL again, on the release commit of the new version ("Before a release"). No later step starts before they pass.
3. The public commit. REL makes the public tree with `make public-tree PUBLIC_DIR=<dir>`, where `<dir>` is a new clone of the public repository, and makes one local commit `LBA <VERSION>` in it, as the part "The public tree" says.
4. The tag `v<VERSION>` on that commit. A pushed tag never moves, and a published asset is never replaced.
5. The push of `main` and of the tag to the public repository `cleotev/browser_agent`.
6. `make check-addresses`, after the push and before the release is made. An address that is not 200 stops the steps here, and a document commit repairs it.
7. The GitHub release `v<VERSION>`, with the four assets of the REL run and with the changelog entry of the version as its text, as in "PUB", step 8.
8. The compare of the SHA-256 of each published asset with the REL record, as in "PUB", step 9.
9. A second run of the install command on the release build, with the new version, in a new tart guest (row KS8 of the guest rows, `test/acceptance/m5/guest/`): exit 0, `lba version` prints the new version, the registration file does not change, and the next session works.

## A release with a new protocol version

A build of one protocol version never works with a build of another: each call returns `protocol_mismatch`. So a release with a new `protocol_version` is one GitHub release with the program and the extension zip, by the steps of the part "A later release", with no pre-release. Both are assets of that one release.

Chrome never updates an unpacked copy, so the update of the extension is a step of the user. The README part "Upgrade" gives both steps in one order: the install command, the zip, the reload of the extension, and a new start of the client.

Version 0.5.0 is the first release, so it does not use this part.

## Withdraw a release

- **The program.** Mark the release before as the latest, or mark the bad release as a pre-release. The address `releases/latest/download/install.sh` takes only the release with the mark "latest", and it never takes a pre-release:

  ```sh
  gh release edit v<the version before> --repo cleotev/browser_agent --latest
  gh release edit v<the bad version> --repo cleotev/browser_agent --prerelease
  ```

  Never delete a tag, and never replace an asset.
- **The extension.** The zip is an asset of the same release, so it has no step of its own. LBA has no store item.
- **The changelog.** The entry of the bad version gets `Withdrawn: <reason>. Use <version>.` as its first line, and a document commit puts it on the public `main`.

The install command of one given release, as the README and the fault guide give it:

```sh
curl -fsSL https://github.com/cleotev/browser_agent/releases/download/v<version>/install.sh | sh
```

## After a release

LBA sends no telemetry and never looks for a new version. So the author reads two signals by hand:

- the download count of each asset: `gh release view v<VERSION> --repo cleotev/browser_agent --json assets`;
- the reports in the issues of the public repository.

The person sets a date for the first read at PUB and at each later release, and the record names it.
