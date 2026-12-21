import { describe, expect, it } from "vitest";
import { holdsOnlyQuestions, rowHoldsOnlyAQuestion } from "./questions.ts";

const post = (template?: string) => ({ attachments: [{ index: 0, template }] });

describe("what there is to share", () => {
  it("has nothing to share while every version is a question", () => {
    expect(holdsOnlyQuestions([post("options"), post("decision")])).toBe(true);
    expect(holdsOnlyQuestions([{ question_only: true, attachments: [{ index: 0, template: "poll" }] }])).toBe(true);
    expect(holdsOnlyQuestions([post("decision")])).toBe(true);
    expect(holdsOnlyQuestions([post("decision"), post("report")])).toBe(false);
    expect(holdsOnlyQuestions([{ attachments: [{ index: 0 }, { index: 1, template: "decision" }] }])).toBe(false);
    expect(holdsOnlyQuestions([])).toBe(false);
  });
  it("judges a library row by its one version when the source does not say", () => {
    expect(rowHoldsOnlyAQuestion({ template: "options", posts: 1 })).toBe(true);
    expect(rowHoldsOnlyAQuestion({ template: "decision", posts: 1 })).toBe(true);
    expect(rowHoldsOnlyAQuestion({ template: "decision", posts: 2 })).toBe(false);
    expect(rowHoldsOnlyAQuestion({ template: "report", posts: 1 })).toBe(false);
    expect(rowHoldsOnlyAQuestion({ posts: 0 })).toBe(false);
  });
});
