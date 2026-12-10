# Security policy

## Report a security problem

Use the private vulnerability report of GitHub: open the tab "Security" of the repository `cleotev/browser_agent`, then press "Report a vulnerability". Only the maintainers see the report. Do not report a security problem in a public place, such as the issues of the repository. Put no secret, no password, and no private address in a report.

What to expect:

1. **A fix goes only into the newest release.** An older release gets no fix.
2. **No answer time.** LBA promises no time for an answer or for a fix.
3. **How a fix reaches you.** A fix comes in a new release. Its entry in [CHANGELOG.md](CHANGELOG.md) starts with the line `Security release.`. Run the install command again for `lba`, and get the new zip of the extension by the part [Upgrade](README.md#upgrade) of the README. LBA never looks for a new version itself, so watch the releases of the repository `cleotev/browser_agent`.

## The threat model

[docs/user/SECURITY.md](docs/user/SECURITY.md) has the threat model of LBA: what it protects against a hostile web page, a hostile program on this computer, and a hostile MCP client, where the code enforces each claim, and which test proves it.

## The limits

[docs/user/LIMITS.md](docs/user/LIMITS.md) has what LBA does not protect.
