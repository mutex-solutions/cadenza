// A page's Edit and a new page's form, as their tests open them.
import { Suspense } from "react";
import { fireEvent, screen } from "@testing-library/react";
import { heardFeatures } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { BlockButton } from "../../../app/BlockButton.tsx";
import { matchRoute } from "../../../app/registry.ts";
import { ROUTES } from "../../../app/routes.ts";
import { makeServices, renderWith, thread, type Routes } from "../../../app/test/helpers.tsx";

export const entry = (kind: string, name: string, source = "builtin") => ({
  kind,
  name,
  source,
  group: "reports",
  version: 1,
  use_for: "",
});
export const post = (template: string, slots: object[], seq = 1): PostView => ({
  id: `p${seq}`,
  title: "My page",
  created_at: 1,
  seq,
  attachments: [{ index: 0, template, version: 1, data: { slots } }],
});
export const threadOf = (...posts: PostView[]) => ({
  "GET /api/v1/threads/t1": () => ({ body: { thread: thread("t1"), posts, questions: [], replies: [] } }),
});
export const saves = { "POST /api/v1/artifacts/t1/page": () => ({ body: { artifact_id: "t1", post_id: "p2", version: 2 } }) };

/** The Edit button of a page, pressed. */
export function editPage(page: PostView, routes: Routes, refresh = () => {}) {
  const { services, f } = makeServices(routes);
  heardFeatures(services.client, ["templates"]);
  const shown = renderWith(
    <Suspense>
      <BlockButton id="t1" post={page} refresh={refresh} />
    </Suspense>,
    services,
  );
  fireEvent.click(screen.getByText("Edit"));
  return { f, services, ...shown };
}

/** New from a template or block with this definition. */
export function newPage(kind: string, name: string, definition: object, routes: Routes = {}, source = "builtin") {
  const { services, f } = makeServices({
    [`GET /api/v1/catalog/${kind}/${name}`]: () => ({ body: { entry: entry(kind, name, source), definition, versions: [], used_in: [] } }),
    "POST /api/v1/artifacts/pages": () => ({ body: { artifact_id: "t_new" } }),
    "POST /api/v1/pages/preview": () => ({ body: { view: { slots: [] } } }),
    ...routes,
  });
  heardFeatures(services.client, ["templates"]);
  const match = matchRoute(ROUTES, `/templates/new/${kind}/${name}`)!;
  const Screen = match.route.component;
  const shown = renderWith(
    <Suspense>
      <Screen params={match.params} />
    </Suspense>,
    services,
  );
  return { f, services, ...shown };
}
