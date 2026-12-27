import { act, screen } from "@testing-library/react";
import { Suspense } from "react";
import { expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { OwnerSetup } from "./OwnerSetup.tsx";

it("keeps the setup link when React throws the first drawing away, and clears it from the address", async () => {
  history.replaceState(null, "", "/setup/email#token=tok1&email=owner%40example.com");
  let there = false;
  let come!: () => void;
  const loading = new Promise<void>((done) => (come = done));
  const Late = () => {
    // How a part says that it still loads
    if (!there) throw loading;
    return null;
  };
  renderWith(
    <Suspense>
      <OwnerSetup onDone={() => undefined} />
      <Late />
    </Suspense>,
    makeServices({}).services,
  );
  there = true;
  await act(async () => come());
  expect(screen.getByRole("heading", { name: "Finish setting up" })).toBeTruthy();
  expect(screen.getByText(/code emailed to owner@example\.com/)).toBeTruthy();
  expect(location.pathname + location.hash).toBe("/");
});
