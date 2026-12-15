import { useSyncExternalStore } from "react";
import type { RouteProps } from "../app/registry.ts";
import { useServices, useSync } from "../app/services.tsx";
import { PageHeader, type Crumb } from "../app/shell/PageHeader.tsx";
import ThreadPage from "./Thread.tsx";

/**
 * The artifact at /a/<id>, shown with the v0.1 thread screen inside the new
 * shell until the v0.2 reading view (src/features/artifact) replaces it.
 */
export default function ArtifactInterim({ params }: RouteProps) {
  const id = params.id ?? "";
  const { library } = useServices();
  const sync = useSync();
  const item = useSyncExternalStore(library.subscribe, () => library.getState().items.find((i) => i.id === id));
  const thread = sync.threads[id]?.thread;
  const title = item?.title ?? thread?.title ?? "";
  const crumbs: Crumb[] = [];
  const machine = item?.machine ?? thread?.machine;
  if (machine) crumbs.push({ label: machine });
  if (item?.repo && item.session_id) {
    const session = item.session_id;
    crumbs.push({ label: item.repo, onClick: () => library.setFilters((f) => ({ ...f, session })) });
  }
  crumbs.push({ label: title });
  return (
    <>
      <PageHeader crumbs={crumbs} />
      <div className="legacy page-pad">
        <ThreadPage id={id} />
      </div>
    </>
  );
}
