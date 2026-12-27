// The picker's code comes from the server on first use, and the note stays on the screen however long that takes.
import { Suspense } from "react";
import { fireEvent, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { BlockButton } from "./BlockButton.tsx";
import { makeServices, renderWith } from "./test/helpers.tsx";

const code = vi.hoisted(() => {
  let arrive = () => {};
  const wait = new Promise<void>((r) => (arrive = r));
  return { wait, arrive: () => arrive() };
});
vi.mock("../features/templates/BlockDialog.tsx", async () => {
  await code.wait;
  return { default: () => <p>Pick a block</p> };
});

it("keeps the note on the screen while the block picker waits for the server", async () => {
  const { services } = makeServices({});
  heardFeatures(services.client, ["templates"]);
  renderWith(
    <Suspense fallback={<p>Loading…</p>}>
      <p>My words</p>
      <BlockButton insert={() => {}} />
    </Suspense>,
    services,
  );
  fireEvent.click(screen.getByText("Add a block"));
  expect(screen.queryByText("Loading…")).toBeNull();
  expect(screen.getByText("My words").style.display).toBe("");
  code.arrive();
  expect(await screen.findByText("Pick a block")).toBeTruthy();
});
