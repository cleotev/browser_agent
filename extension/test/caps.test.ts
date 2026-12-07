// The cap of a url, a path, and a header value of a P1 page entry (spec 17.5, Rules for each P1
// tool, item 8; AM46): download_log uses it (#407).

import assert from "node:assert/strict";
import { test } from "node:test";
import { CAP_CODE_POINTS, capText, capUrl } from "../dist/caps.js";

test("a url and a path keep 2,000 code points, cut at a code point border, and a data: url keeps only its scheme and media type (spec 17.5, Rules for each P1 tool, item 8)", () => {
  assert.equal(CAP_CODE_POINTS, 2_000);
  assert.equal(capText("😀".repeat(2001)), "😀".repeat(2000), "2,000 code points, 4,000 UTF-16 units");
  assert.equal(capText(`a${"😀".repeat(2000)}`), `a${"😀".repeat(1999)}`, "no lone surrogate at the cut");
  const full = "b".repeat(2000);
  assert.equal(capText(full), full, "a text of 2,000 code points stays");
  assert.equal(capText(""), "");

  assert.equal(capUrl(`http://h/${"a".repeat(3000)}`).length, 2000);
  assert.equal(capUrl("data:image/png;base64,iVBOR"), "data:image/png");
  assert.equal(capUrl("data:text/plain;charset=utf-8,hi"), "data:text/plain");
  assert.equal(capUrl("DATA:,x"), "data:", "a data: url with no media type keeps its scheme");
  assert.equal(capUrl(`data:text/plain,${"x".repeat(3000)}`), "data:text/plain", "the content never stays");
  assert.equal(capUrl(`data:${"x".repeat(3000)}`), "data:", "a data: url with no ; and no , keeps no part of its content");
  const blob = "blob:http://127.0.0.1:8765/5d1f9f9e-2c4b-4a7e-9a55-8f1d3c0b6a21";
  assert.equal(capUrl(blob), blob, "a blob: url under the cap stays");
});
