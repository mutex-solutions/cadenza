import { screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { S } from "@cadenza/strings";
import { LoadingBoundary } from "../../../app/lazy.ts";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { artifactRoutes } from "../routes.tsx";

// The editor's own file is asked for and doesn't come.
const asked = vi.hoisted(() => vi.fn());
vi.mock("./NotePage.tsx", () => {
  asked();
  return new Promise(() => undefined);
});

it("says Loading until the editor's own file is here, not only the screen's", async () => {
  const Edit = artifactRoutes.routes.find((r) => r.name === "edit")!.component;
  const { services } = makeServices({});
  renderWith(
    <LoadingBoundary fallback={<p>{S.app.loading}</p>}>
      <Edit params={{ id: "a1" }} />
    </LoadingBoundary>,
    services,
  );
  await waitFor(() => expect(asked).toHaveBeenCalled());
  expect(screen.getByText(S.app.loading)).toBeTruthy();
});
