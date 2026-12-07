import { fitPromptWindow } from "./prompt_fit.js";
import { bootPromptWindow, windowParts } from "./prompt_view.js";

// The fit observes the inner box of the scroll part and the answer area before the first
// paint puts them in the page, so it sees that paint too (spec 17.4, Prompt page, item 7;
// #332, #464).
const parts = windowParts(document);
fitPromptWindow(window, parts);
void bootPromptWindow(document, () => window.close(), parts);
