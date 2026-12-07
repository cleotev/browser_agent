// find: the kept nodes whose name holds the query, in page order (spec 17.3, Results,
// item 2). It searches the stored tree when freshTable holds it (spec 17.3, Refs,
// record item 10), and then sends no CDP command and does not attach. Else it reads
// the tree once. The daemon checks `query` and `max_results`.

import { checkCaptcha } from "../captcha.js";
import { withCall } from "../cdp.js";
import { detachedError } from "../cdp_errors.js";
import { landedPage } from "../checks/pipeline.js";
import type { ToolHandler } from "../dispatch.js";
import { ToolError } from "../dispatch.js";
import { readMask } from "../secrets.js";
import { commitTree, findMatches, freshTable, readTree, tableOf } from "../tree.js";

const DEFAULT_MAX_RESULTS = 5;

// The commit and the matches come after the last await of the read, as in read_page. A
// stored tree that a reset took during the call leaves no table. A name under a masked node
// reads `***`, so a guessed value gives no match (spec 17.4, Secrets, item 10; A9). A find
// that read the tree then runs the CAPTCHA check on the stored tree, and the response waits
// for the start of a handover, as in read_page. A find on a fresh stored tree reads nothing
// and runs no check (#468).
export const find: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const tabId = call.args.tab_id as number;
    const query = call.args.query as string;
    const maxResults = (call.args.max_results as number | undefined) ?? DEFAULT_MAX_RESULTS;
    const read = freshTable(tabId) === undefined ? await readTree(session, tabId) : undefined;
    const [page, mask] = await Promise.all([landedPage(call, tabId), readMask(tabId)]);
    const table = read === undefined ? tableOf(tabId) : commitTree(tabId, read);
    if (table === undefined) throw new ToolError(detachedError(tabId));
    const matches = findMatches(table, query, maxResults, mask);
    if (read !== undefined) await checkCaptcha(tabId, call.client);
    return {
      tab_id: tabId,
      page: { ...page, matches },
      result: { generation: table.generation },
    };
  });
