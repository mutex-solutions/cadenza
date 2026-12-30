import { render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { firstCardView, type RequestCard } from "@cadenza/app-state/keys/card";
import { midnightRequest } from "@cadenza/app-state/test/keys";
import { KeyCard } from "./KeyCard.tsx";
import type { KnownRow } from "@cadenza/app-state/keys/known";

it("names the local end after midnight at 320px with large text", () => {
  const asked = new Date(2026, 11, 30, 23, 50).getTime() / 1000;
  const now = asked + 480;
  vi.spyOn(Date, "now").mockReturnValue(now * 1000);
  const request = midnightRequest(asked);
  const end = new Date((asked + 900) * 1000);
  const day = end.toLocaleDateString(undefined, { weekday: "short" });
  const clock = end.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" }).replaceAll(" ", "\u00a0");
  const known = { computer: "Studio", row: { machine: "m", asked } } as KnownRow;
  try {
    render(
      <div style={{ width: 320, fontSize: "200%" }}>
        <KeyCard
          known={known}
          request={request}
          view={{ ...firstCardView, now, known, step: "open", pick: 900 }}
          card={{} as RequestCard}
        />
      </div>,
    );
    expect(screen.getByRole("button", { name: `Give until ${day} ${clock}` })).toBeTruthy();
  } finally {
    vi.restoreAllMocks();
  }
});
