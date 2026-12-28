import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AgentLinks } from "./AgentLinks.tsx";
import { sent } from "./fixtures.ts";

it("links only to a copy's page, shows any other address as text, and unpublishes after asking", async () => {
  const bad = ["https://other.test/login", "cadenza://add-source?url=https://other.test", "javascript:x()"];
  const links = [sent(), ...bad.map((link, i) => sent({ id: `bad${i}`, title: `Bad ${i}`, link }))];
  const { services, f } = makeServices({
    "GET /api/v1/version": () => ({ body: { features: ["agent-publishing"] } }),
    "GET /api/v1/agent-links": () => ({ body: { copies: links } }),
    "GET /api/v1/machines": () => ({ body: { machines: [] } }),
    "DELETE /api/v1/copies/sc1": () => ({ body: {} }),
  });
  const changed = vi.fn();
  renderWith(<AgentLinks onChanged={changed} />, services);
  await screen.findByText(bad[0]!);
  expect(screen.getAllByRole("link").map((l) => l.getAttribute("href"))).toEqual(["https://mutex.test/p/x"]);
  for (const link of bad) expect(screen.getByText(link)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Unpublish Plan" }));
  expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(0);
  fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Unpublish" }));
  await waitFor(() => expect(changed).toHaveBeenCalled());
  expect(f.of("DELETE", "/api/v1/copies/sc1")).toHaveLength(1);
});
