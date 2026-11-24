// secret_site, the inner first step of type_secret (spec 17.4, Secrets, items 2 and 3; D48,
// ruling R2): the checks of an act on the ref, then the site key of the top page and of the frame
// of the ref, which the daemon matches to a section of the secrets file. The pipeline ran the act
// steps before this handler: the owner, Stop, the state, the dialog, the block lists, the top
// site, and ask_each, whose grant the act after it uses too (A2). Here come the ref (stale_ref,
// also for a frame session with no URL yet) and the site of its frame (a `site` prompt). It sends
// no CDP command and does not attach (spec 18.1, the row secret_site). The daemon sends it with
// `inner: true`, so the panel log has no row for it (ring.ts). Its result has no page.

import type { ToolHandler } from "../dispatch.js";
import { ToolError, text } from "../dispatch.js";
import { secretSiteMismatch, sitesOf } from "../secrets.js";
import { refTarget } from "./act.js";

// A top page with no site key, as about:blank, has no secret: secret_site_mismatch.
export const secretSite: ToolHandler = async (call) => {
  const tabId = call.args.tab_id as number;
  const target = await refTarget(call, text(call.args.ref));
  const sites = await sitesOf(tabId, target.frameId);
  if (sites === null) throw new ToolError(secretSiteMismatch());
  return { result: { tab_id: tabId, result: { top_site: sites.top, frame_site: sites.frame } }, cdp: [] };
};
