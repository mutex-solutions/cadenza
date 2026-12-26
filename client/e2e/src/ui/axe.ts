// Run axe on the current page, or the part of it that selector names, and list its serious and critical violations, one line per element.
import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";

const TAGS = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"];

export async function axeProblems(page: Page, selector = "html"): Promise<string[]> {
  const { violations } = await new AxeBuilder({ page })
    .include(selector)
    .withTags(TAGS)
    // Experimental in axe: it wants hint lines and short times ("2h") inside the name. Our names start with
    // the visible label and read the hint as a description, which is what WCAG 2.5.3 asks.
    .disableRules(["label-content-name-mismatch"])
    .analyze();
  return violations
    .filter((v) => v.impact === "serious" || v.impact === "critical")
    .flatMap((v) => v.nodes.map((n) => `${v.id}: ${n.target.join(" ")}: ${n.failureSummary?.split("\n")[1]?.trim() ?? v.help}`));
}
