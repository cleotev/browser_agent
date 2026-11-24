// The step `block` of the pipeline (spec 17.4, Order of the checks, step 5): the block
// lists on the URL of the tab and on a target URL, with site_blocked. #253 fills it.
// Until then it passes.

import type { Check } from "./pipeline.js";

export const blockCheck: Check = async () => null;
