# Developer setup

These steps set up a development copy of the LBA extension in Chrome. The first release is macOS arm64 and Google Chrome only.

## Extension ID

The ID is fixed, because `extension/manifest.json` holds the `key` field. It stays the same on each computer and in each folder.

Extension ID: `agmbedgicndepfbaimjnlidgbflgijio`

## Build

The build needs Go 1.27 and Node.js with npm. `make test` also needs a Node.js version that runs `.ts` files with no flag, which is 22.18 or later (from general knowledge). Node.js 26.11.1 is the verified version.

```sh
make build
```

Git ignores `extension/dist/`, so build before you load the extension. The manifest points to `dist/worker.js`, and Chrome cannot start the worker if this file is missing.

## The extension key (one time, already done)

The key was made on 2026-11-04. The private key is at `~/.config/lba/extension-key.pem`, with mode 600, in a directory with mode 700. It is not in git, and it must stay out of git.

A new clone does not make a key. The public part in `manifest.json` is sufficient to build and load the extension.

**Do not make a new key.** A new key changes the extension ID, and a new ID breaks `allowed_origins` in the native messaging registration file.

This record shows the recipe that made the key. It refuses to overwrite a key that exists. Its output is the `key` value in the manifest.

```sh
(
  set -eu
  umask 077
  key="$HOME/.config/lba/extension-key.pem"
  mkdir -p "$(dirname "$key")"
  chmod 700 "$(dirname "$key")"
  if [ -e "$key" ]; then echo "refusing to overwrite $key" >&2; exit 1; fi
  openssl genrsa -out "$key" 2048
  chmod 600 "$key"
  openssl rsa -in "$key" -pubout -outform DER | base64 | tr -d '\n'
)
```

The ID is the first 32 hex digits of the SHA-256 of the public key in DER form, with the digits 0 to f changed to the letters a to p.

## Load unpacked

1. Open `chrome://extensions`.
2. Turn on Developer mode.
3. Click Load unpacked.
4. Choose the `extension/` folder of this repository.
5. Compare the ID on the extension card with the ID at the top of this file.

If the IDs are different, stop. Do not continue until you find the cause.

## Pin the toolbar icon

1. Click the Extensions icon (the puzzle piece) in the Chrome toolbar.
2. Find Local Browser Agent.
3. Click its pin icon.

## Test profile

Keep tests away from your usual browsing data.

1. Click your profile icon in the Chrome toolbar, and add a new profile.
2. Name it so that you can recognize it as the test profile.
3. Do the steps in "Load unpacked" and "Pin the toolbar icon" in this profile too. An unpacked extension is loaded for one profile only.
