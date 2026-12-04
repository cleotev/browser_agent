// downloads_list (spec 17.5, downloads_list, item 3; D30, AM6, AM41, AM49): the download_log list
// of the client id of the call, newest first, cut to max (default 10 here, AM41), each entry with
// only id, name, path?, url, and state, so tab_id and at stay in the store. The tool has no tab:
// the page has url and title as empty strings, the result has no tab_id, and the page always has
// downloads, also an empty list, because the daemon takes a page with no tab only with downloads
// (Rules for each P1 tool, item 7). No CDP command (section 18.1).

import type { ToolHandler } from "../dispatch.js";
import { logOf } from "../downloads.js";
import type { DownloadEntry } from "../proto.js";

const DEFAULT_MAX = 10;

export const downloadsList: ToolHandler = async ({ client, args }) => {
  const max = typeof args.max === "number" ? args.max : DEFAULT_MAX;
  const downloads: DownloadEntry[] = (await logOf(client))
    .slice(0, max)
    .map(({ id, name, path, url, state }) => ({ id, name, ...(path === undefined ? {} : { path }), url, state }));
  return { result: { page: { untrusted: true, url: "", title: "", downloads }, result: {} }, cdp: [] };
};
