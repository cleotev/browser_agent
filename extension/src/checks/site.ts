// The step `site` of the pipeline (spec 17.4, Order of the checks, step 6): the site
// permission of the top site, or of a target URL, which asks with a `site` prompt. #252
// fills it. Until then it passes.

import type { Check } from "./pipeline.js";

export const siteCheck: Check = async () => null;
