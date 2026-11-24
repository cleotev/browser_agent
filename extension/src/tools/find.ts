// find: the kept nodes whose name holds the query, in page order (spec 17.3, Results,
// item 2). It searches the stored tree when freshTable holds it (spec 17.3, Refs,
// record item 10), and then sends no CDP command and does not attach. Else it reads
// the tree once. The daemon checks `query` and `max_results`.

import { withCall } from "../cdp.js";
import { detachedError } from "../cdp_errors.js";
import { need } from "../checks/pipeline.js";
import { landedSite } from "../checks/site.js";
import type { ToolHandler } from "../dispatch.js";
import { ToolError } from "../dispatch.js";
import { loadedPage } from "../tab_read.js";
import { commitTree, findMatches, freshTable, readTree, tableOf } from "../tree.js";

const DEFAULT_MAX_RESULTS = 5;

// The commit comes after the last await, as in read_page. A stored tree that a reset
// took during the call leaves no table.
export const find: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const tabId = call.args.tab_id as number;
    const query = call.args.query as string;
    const maxResults = (call.args.max_results as number | undefined) ?? DEFAULT_MAX_RESULTS;
    const read = freshTable(tabId) === undefined ? await readTree(session, tabId) : undefined;
    // The site of the page that was read (spec 17.4, Site permission, item 11 (7)).
    await need(call, await landedSite(call, tabId));
    const page = await loadedPage(call.client, tabId);
    const table = read === undefined ? tableOf(tabId) : commitTree(tabId, read);
    if (table === undefined) throw new ToolError(detachedError(tabId));
    return {
      tab_id: tabId,
      page: { ...page, matches: findMatches(table, query, maxResults) },
      result: { generation: table.generation },
    };
  });
