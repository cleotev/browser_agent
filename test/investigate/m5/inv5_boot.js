// The boot file of row K7 of the M5 investigation kit (#482). run.sh copies it into each
// test copy of the extension as dist/inv5_boot.js and imports it first in dist/worker.js,
// so it runs at each start of the worker of a scratch Chrome of the row.
// test/investigate/m5/README.md, row K7, has the rest.
//
// It sends one request to the page server of the run, which logs the path of each
// request. With "connect-src 'none'" in the manifest of the copy, Chrome stops the
// request, and the log has no such line. The copy gets no host permission for it: the
// request is a no-cors GET, which needs none.
//
// The extension folder of the repository never holds this file, so a release does not
// either.

// run.sh rewrites the two lines below in its copy, to the port of its page server and
// to the name of the copy. It finds each line by its start, so keep each line whole and
// keep only one such line.
const BASE = "http://127.0.0.1:8765";
const COPY = "none";

fetch(`${BASE}/204?page=inv5&ev=fetch&copy=${COPY}`, {
  mode: "no-cors",
  cache: "no-store",
  credentials: "omit",
}).then(
  () => {},
  () => {},
);
