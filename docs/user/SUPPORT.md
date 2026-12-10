# Support list

This list is for LBA 0.5.0. Read it before you install LBA, to learn if your computer works with it.

## What you need

- A Mac with Apple silicon (arm64).
- macOS 26 or later.
- Google Chrome, the stable channel, at `/Applications/Google Chrome.app`, version 125 or later.
- An MCP client that starts a local server over stdio, such as Claude Code or Hermes.

## Tested versions

This release was tested with Chrome 159 and Chrome 158, on macOS 26 and on macOS 27:

| Runs | Date | Chrome | macOS | Computer |
|---|---|---|---|---|
| The test runs of this release | 2026-12-09 | 159.0.8154.58 | 26.6.2 | A virtual Mac on Apple silicon |
| The test runs with real MCP clients and models, on the code of that day | 2026-12-02 | 158.0.8127.107 | 27.0.1 | A Mac with Apple silicon |

The MCP clients of the runs of 2026-12-02 were Claude Code 2.1.333 and Hermes `ae2a81c`.

Earlier test runs of LBA used Chrome 156 and Chrome 157 too. No run was on a Chrome below 156. So the minimum version 125 comes from the documents of Chrome, and not from a run: Chrome 125 is the first version with the flat debugger sessions of `chrome.debugger`, which LBA uses for the frames of a page.

Chrome updates itself. A version newer than the tested one is not tested.

## Minimum versions

macOS 26 is the oldest system that a run was on.

Minimum macOS version: `26`

Minimum Chrome version: `125`

Tested Chrome version: `159`

Go version for a build: `1.27`

## Not supported

- A Mac with an Intel processor.
- Linux and Windows.
- Another Chromium browser: Chrome Beta, Chrome Canary, Chromium, Brave, and Edge. `lba register` writes its file only in the folder of Google Chrome, the stable channel, and `browser_launch` starts only `/Applications/Google Chrome.app`.

On a system that is not supported, the install command stops with a message and writes nothing: on a system other than macOS, on a Mac with an Intel processor, on a macOS older than 26, and when Google Chrome is not in `/Applications`. The install command does not check the version of Chrome. `lba doctor` does: its check `chrome` prints a fault for a Chrome older than 125.

## Limits of the computer

- **The path of your home folder can have 55 bytes at most.** LBA makes a socket at `<home>/Library/Application Support/lba/sock/<pid>.sock`, and the path of a socket has a limit of 103 bytes. With a process id of 5 digits, the part after the home folder takes 48 bytes. With a longer home folder path, `lba mcp` does not start. `lba doctor` prints the length in its check `socket path`.
- **Two folders must have the mode 0700:** `~/Library/Application Support/lba` and its folder `sock`. With that mode, only your user can read, write, and open them. LBA makes each of them with the mode 0700, and it never changes a folder that exists. So with another mode, `lba mcp` does not start. `lba doctor` checks both, in its checks `state folder` and `socket folder`, and its fix gives the `chmod` command.

## The program has no Apple signature

The program `lba` has the ad hoc signature of the Go linker. It has no Developer ID signature of Apple, and it is not notarized.

The install command gets the program with `curl`. `curl` sets no quarantine mark on the file, so macOS starts the program. The test runs of this release measured this on macOS 26.6.2.

A browser sets the quarantine mark on a file that it downloads, and Gatekeeper of macOS blocks a program with that mark that is not notarized (from general knowledge of macOS). So get the program with the install command, and not with a browser. The test runs of this release do not show that block: on their virtual Mac, with System Integrity Protection off, a copy with the mark still ran. The part [macOS blocks the program](FAULTS.md#macos-blocks-the-program) of the fault guide has the step for such a copy.

## Build from source

- Go 1.27 builds the program, with `go install` or with `make build`. The README has the `go install` command, in step 1 of its [quick start](../../README.md#quick-start).
- `make build` builds the program and the extension from a clone of this repository. The build of the extension also needs Node.js. [docs/DEV_SETUP.md](../DEV_SETUP.md) has the steps.
