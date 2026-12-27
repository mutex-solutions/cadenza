import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { whenHeard } from "@cadenza/app-state";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { speaks } from "../../app/test/spoken.ts";
import { LoginSteps } from "./LoginSteps.tsx";

it("says Copied in a line that was there before, so a screen reader hears it", async () => {
  Object.defineProperty(navigator, "clipboard", { value: { writeText: async () => {} }, configurable: true });
  const { services } = makeServices({ "GET /api/v1/version": () => ({ body: { server: "1", api: 1 } }) });
  renderWith(<LoginSteps />, services);
  const line = screen.getAllByRole("status")[0]!;
  expect(line.textContent).toBe("");
  fireEvent.click(screen.getByRole("button", { name: "Copy the install command" }));
  await waitFor(() => expect(line.textContent).toBe("Copied"));
  const again = () => act(async () => void fireEvent.click(screen.getByRole("button", { name: "Copy the install command" })));
  expect(await speaks(line, again)).toBe(true);
  // The browser refuses this time: the line no longer says Copied beside the error.
  Object.defineProperty(navigator, "clipboard", { value: undefined, configurable: true });
  Object.defineProperty(document, "execCommand", { value: () => false, configurable: true });
  await again();
  expect(line.textContent).toBe("");
  expect(screen.getByRole("alert").textContent).toMatch(/^The line is selected/);
  Reflect.deleteProperty(document, "execCommand");
});

it("tells the other sections what the server says it can do", async () => {
  const { services } = makeServices({ "GET /api/v1/version": () => ({ body: { features: ["share"] } }) });
  const heard = vi.fn();
  whenHeard(services.client, heard);
  renderWith(<LoginSteps />, services);
  await waitFor(() => expect(heard).toHaveBeenCalledWith(["share"]));
});
