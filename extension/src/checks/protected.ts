// The step `protected` of the pipeline (spec 17.4, Order of the checks, step 9; A13). It
// runs for navigate, tab_open, each act, and the inner secret_site. For an action with no
// protected step in its handler (type, scroll, select, hover, dialog, other keys) the mode
// ask_each asks here, before the handler and before the ref check (#262). For an action
// with a protected step in its handler (a click, a drag, and the keys of #256), this step
// lets the call pass, and the handler asks after the aim (#255, #256), so no call asks two
// times. A declined target of a navigate or a tab_open asks here too (#256). #256, #259,
// and #262 fill it. Until then it passes.

import type { Check } from "./pipeline.js";

export const protectedCheck: Check = async () => null;
