import mermaid from "mermaid";
import { describe, expect, it } from "vitest";
import diagrams from "../../../../../internal/template/testdata/mermaid.json";

const draws = (source: string): Promise<boolean> =>
  mermaid.parse(source).then(
    () => true,
    () => false,
  );

// The server tells an agent what keeps its diagram from being drawn (internal/template/mermaid.go), without a Mermaid of
// its own. Its test reads the same file.
describe("the mistakes the server finds in a diagram", () => {
  it("are the ones Mermaid refuses, and what it suggests is drawn", async () => {
    const wrong: string[] = [];
    for (const d of diagrams as { name: string; source: string; mistake?: string; corrected?: string }[]) {
      if ((await draws(d.source)) !== !d.mistake) wrong.push(d.name);
      if (d.corrected && !(await draws(d.corrected))) wrong.push(`${d.name}, corrected`);
    }
    expect(wrong).toEqual([]);
  }, 30_000);
});
