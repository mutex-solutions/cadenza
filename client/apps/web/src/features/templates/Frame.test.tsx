// A card uses the same closed page as the larger preview.
import { render } from "@testing-library/react";
import { expect, it } from "vitest";
import { CardFrame } from "./Frame.tsx";

it("keeps a card's template without connection hints", () => {
  const html = '<template><link rel="dns-prefetch">Notes</template>';
  const { container } = render(<CardFrame html={html} title="Notes" />);
  const page = container.querySelector("iframe")?.srcdoc;
  expect(page).toContain("Notes");
  expect(page).not.toContain("dns-prefetch");
});
