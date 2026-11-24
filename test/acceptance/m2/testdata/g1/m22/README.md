# g1/m22: hand-made samples of the rows that M2.2 changed

Issue #264 removed the loopback guard of M2.1 and changed the rows UC27 and UC39 of the
M2.1 gate (`test/acceptance/m2/verdict_rows.go`). The files under `g1/pass` and
`g1/broken` are the evidence of M2.1 and stay as they are. The files here are made by
hand from `g1/pass`, with the answers of the M2.2 code. They are not captured. The live
run G3 (the gate step of #265) gives the real ones.

- `pass/` holds only the files of a good run that change: `uc27.out` and
  `uc27.audit.jsonl` (each act gives a result with `ok: true`, and its `end` line has the
  click commands with `DOMSnapshot.captureSnapshot` and `Input.dispatchMouseEvent`), and
  `uc39.out` and `uc39.audit.jsonl` (the navigate gives `method: "link_click"`, and its
  `end` line has the commands of the `link_click` path). Each `tab_open` `end` line has the
  tree read after the load. A good run of G1 is `g1/pass` with `pass/` over it: a file here
  replaces the file of the same name. The call lists (`*.json`) do not change, so none is
  here.
- UC39 passes in one of two forms. (A) The method is `link_click`, and the `end` line has
  an `Input` command: the form of `pass/`. (B) The method is `direct`, the `end` line has
  `Input.dispatchMouseEvent` (the click of the `link_click` path) and `Page.navigate` (its
  fallback), and the page is on another URL of the site of the target. B is the known
  limit of spec 17.3, Guard, item 8: the server of the href answers with a redirect
  (`iana.org` to `www.iana.org`, as the page of `g1/pass/uc39.out` shows), so the URL
  check after the click fails and `direct` loads the target again. The site is the last
  two labels of the host. `redirect/` holds `uc39.out` and `uc39.audit.jsonl` of form B,
  over `g1/pass` and `pass/`.
- `broken/<case>` holds the broken case of one row, over that good run:
  - `UC27`: the act on `https://example.com/` gives `site_not_allowed` after a decline.
  - `UC27-wait`: the frame wait gives `met: false` after the limit.
  - `UC39`: the navigate gives `direct` with no `Input` command, as on a page whose site
    has no saved answer (A17).
  - `UC39-nolink`: the read has no link "Learn more".
  - `UC39-offsite`: the navigate gives `direct` after the click, on a page of another
    site than the target.

The other broken cases of these rows, `g1/broken/UC27-value` and `g1/broken/UC39-href`,
change only a call list, so they lie over the same good run as they are.
