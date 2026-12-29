import { screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { LoadingBoundary } from "../../app/lazy.ts";
import { matchRoute } from "../../app/registry.ts";
import { ROUTES } from "../../app/routes.ts";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";

// The form's own file is asked for and doesn't come.
const asked = vi.hoisted(() => vi.fn());
vi.mock("./PageForm.tsx", () => {
  asked();
  return new Promise(() => undefined);
});

it("says Loading until a new page's form is here, not only the screen around it", async () => {
  const { services } = makeServices({});
  heardFeatures(services.client, ["templates"]);
  const match = matchRoute(ROUTES, "/templates/new/template/plan")!;
  const Screen = match.route.component;
  renderWith(
    <LoadingBoundary fallback={<p>{S.app.loading}</p>}>
      <Screen params={match.params} />
    </LoadingBoundary>,
    services,
  );
  await waitFor(() => expect(asked).toHaveBeenCalled());
  expect(screen.getByText(S.app.loading)).toBeTruthy();
});
