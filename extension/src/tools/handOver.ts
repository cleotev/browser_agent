// hand_over (spec 17.4, Hand over and CAPTCHA, item 2, and Requests and results; D58): the
// tab goes to the person for one step, and the alert shows the reason. It uses Chrome
// extension APIs only, so it sends no CDP command (spec 18.1: "None"). A second call on a
// tab in state `user` keeps the first record and gives the same result. The daemon checks
// `reason` (1 to 200 characters) and masks it in the audit log.

import type { ToolHandler } from "../dispatch.js";
import { text } from "../dispatch.js";
import { startHandover } from "../handover.js";
import { loadedPage } from "../tab_read.js";

export const handOver: ToolHandler = async ({ client, args }) => {
  const tabId = args.tab_id as number;
  await startHandover(tabId, client, "request", text(args.reason));
  return { result: { tab_id: tabId, page: await loadedPage(client, tabId), result: { state: "user" } }, cdp: [] };
};
