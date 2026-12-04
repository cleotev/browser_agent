// read_page: the kept nodes of a tab with refs, in page order (spec 17.3, Refs and
// Results, item 1). The daemon checks `filter`, `max_items`, and the type of `cursor`.

import { checkCaptcha } from "../captcha.js";
import { withCall } from "../cdp.js";
import { landedPage } from "../checks/pipeline.js";
import type { ToolHandler } from "../dispatch.js";
import { ToolError } from "../dispatch.js";
import { readMask } from "../secrets.js";
import type { Filter } from "../tree.js";
import { commitTree, pageItems, readTree, staleRefError } from "../tree.js";

const DEFAULT_MAX_ITEMS = 100;
// `g<generation>:<offset>`, with no leading zero, because no call emits one.
const CURSOR = /^g([1-9][0-9]*):(0|[1-9][0-9]*)$/;

interface Cursor {
  generation: number;
  offset: number;
}

// The error text repeats no value, because a model can copy a cursor from a page.
function cursorOf(cursor: string | undefined): Cursor | undefined {
  if (cursor === undefined) return undefined;
  const match = CURSOR.exec(cursor);
  const generation = Number(match?.[1]);
  const offset = Number(match?.[2]);
  if (match !== null && Number.isSafeInteger(generation) && Number.isSafeInteger(offset)) {
    return { generation, offset };
  }
  throw new ToolError({
    code: "bad_args",
    message: "This cursor did not come from read_page.",
    fix: "Call read_page with no cursor to start again.",
    source: "builtin",
  });
}

// The commit, the cursor check, and the items come after the last await of the read, with no
// await between them, so the items, the generation, and the stored tree are of one table. A
// cursor of another generation is stale (spec 17.3, Refs, item 3), also when the read gave
// the same generation. The mask of the tab is read before the commit (spec 17.4, Secrets,
// item 10): a node that this commit finds empty or gone shows no value either way. Then the
// CAPTCHA check runs on that stored tree, also before a stale_ref, and the response waits for
// the start of a handover (#468).
export const readPage: ToolHandler = (call) =>
  withCall(call, async (session) => {
    const tabId = call.args.tab_id as number;
    const filter = call.args.filter as Filter;
    const maxItems = (call.args.max_items as number | undefined) ?? DEFAULT_MAX_ITEMS;
    const cursor = cursorOf(call.args.cursor as string | undefined); // Before any send.
    const read = await readTree(session, tabId);
    const [page, mask] = await Promise.all([landedPage(call, tabId), readMask(tabId)]);
    const table = commitTree(tabId, read);
    const stale = cursor !== undefined && cursor.generation !== table.generation;
    const listed = stale ? undefined : pageItems(table, filter, cursor?.offset ?? 0, maxItems, mask);
    await checkCaptcha(tabId, call.client);
    if (listed === undefined) {
      throw new ToolError({ ...staleRefError(), message: "The page changed since this cursor was made." });
    }
    return {
      tab_id: tabId,
      page: { ...page, items: listed.items },
      result: {
        generation: table.generation,
        ...(listed.moreCursor === undefined ? {} : { more_cursor: listed.moreCursor }),
        ...(table.canvas ? { canvas: true } : {}),
      },
    };
  });
