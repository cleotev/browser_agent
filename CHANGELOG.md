# Changelog

Each release of LBA has one entry in this file, with the newest release first. The program `lba` and the extension have one version number, which the file `VERSION` holds, so one entry is for both.

An entry can start with one of two marks:

- `Security release.` is the first line of the entry of a release that fixes a security problem. Install such a release as soon as you can.
- `Withdrawn: <reason>. Use <version>.` is the first line of the entry of a release that was withdrawn. Do not install such a release.

## 0.5.0 - not released yet

The first public release. It is for macOS on arm64 and for Google Chrome.

- The MCP server `lba mcp`. It lets an MCP client on the same computer work in your Chrome, in a tab group of its own.
- The seventeen tools of the default list: `browser_status`, `browser_launch`, `tab_open`, `tab_close`, `tab_list`, `tab_add`, `navigate`, `page_text`, `read_page`, `find`, `act`, `wait_for`, `hand_over`, `form_fill`, `file_upload`, `downloads_list`, and `clipboard`.
- Five more tools, which are off until you turn them on: `screenshot`, `console_read`, `network_read`, `record_gif`, and `eval_js`.
- The safety features: the permission for each site, the prompt before a protected action, the hold of each download, the block lists and the policy files, the secrets file with `act` `type_secret`, the hand over to you for a CAPTCHA, and the check of page text for instructions to the model.
- The install script `install.sh`.
- `lba version`. It prints the version, the commit, the protocol version, and the Go toolchain of the program.
- `lba doctor`. It checks the install and prints a fix for each fault.
- `lba uninstall`. It removes what the install made.
- The user documents in `docs/user/`.
