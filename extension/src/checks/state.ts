// The step `state` of the pipeline (spec 17.4, Order of the checks, step 3): a tab in the
// state `user` refuses act, navigate, and tab_close with user_has_control. #254 fills it.
// Until then it passes.

import type { Check } from "./pipeline.js";

export const stateCheck: Check = async () => null;
