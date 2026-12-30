import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { endText } from "@cadenza/app-state/keys/times";
import { keyRow, NOW, signedRequest } from "@cadenza/app-state/test/keys";
import { KeyRows } from "./KeyRows.tsx";

it("shows the start and the early stop on the same local clock", () => {
  const request = signedRequest({ duration: 900 });
  const closed = NOW + 240;
  const row = keyRow(request, { given: NOW, duration: 900, until: NOW + 900, state: "closed", result: "stopped", closed });
  render(<KeyRows rows={[{ row, request, computer: "Studio" }]} now={closed} />);
  const text = screen.getByRole("link").textContent;
  expect(text).toContain(`Studio, ${endText(NOW, closed)} until ${endText(closed, closed)} · Stopped`);
  expect(text?.split(endText(closed, closed))).toHaveLength(2);
});
