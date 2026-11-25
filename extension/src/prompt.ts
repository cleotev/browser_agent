import { fitPromptWindow } from "./prompt_fit.js";
import { bootPromptWindow } from "./prompt_view.js";

// The fit observes the body before the first paint, so it sees that paint too (spec 17.4,
// Prompt page, item 7; #332).
fitPromptWindow(window, document.body);
void bootPromptWindow(document, () => window.close());
