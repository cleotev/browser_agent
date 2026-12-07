// The cap of a url, a path, and a header value of a P1 page entry (spec 17.5, Rules for each P1
// tool, item 8; AM46; schema capped_string): 2,000 code points, cut at a code point border, so a
// cut text stays valid UTF-16. A data: url keeps only its scheme and media type, so its content
// reaches no store and no result. download_log uses it (#407), and network_read uses it, with
// cutTo for the 200 code points of an error (#414).

import { advance } from "./dispatch.js";

export const CAP_CODE_POINTS = 2_000;

// The first `points` code points of a value, cut at a code point border.
export function cutTo(value: string, points: number): string {
  // A string has no more code points than UTF-16 units, so a short one needs no walk.
  if (value.length <= points) return value;
  return value.slice(0, advance(value, 0, points));
}

export function capText(value: string): string {
  return cutTo(value, CAP_CODE_POINTS);
}

// data:[<media type>][;<params>][;base64],<data> keeps "data:<media type>". The scheme is case
// insensitive, and the result is written "data:". A media type counts only before a ";" or a ",",
// so a data: url with neither keeps only "data:", and no part of its content.
export function capUrl(url: string): string {
  if (!/^data:/i.test(url)) return capText(url);
  return capText(`data:${/^[^;,]*(?=[;,])/.exec(url.slice("data:".length))?.[0] ?? ""}`);
}

// The file name of a path that the daemon resolved (spec 17.5, file_upload, items 2 and 7): the part
// after the last "/". A macOS file name can hold "\", so this does not split there, as the baseName
// of a download does (downloads.ts). The prompt, the result, and the call ring of file_upload use it
// (#404).
export function fileNameOf(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1);
}
