import { lazy, LoadingBoundary } from "../../app/lazy.ts";
import { Button } from "@cadenza/ui-web";
import { S } from "@cadenza/strings";
import type { RouteProps } from "../../app/registry.ts";
import { usePath } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { SourceServices } from "./SourceServices.tsx";
import { sourceNames } from "./sourceNames.ts";
import { useSources } from "./useSources.ts";
import "./registry.ts";

const Editor = lazy(() => import("../artifact/note/EditScreen.tsx"));
const ArtifactPage = lazy(() => import("../artifact/ArtifactPage.tsx"));

/** An artifact on another source (/sources/<source>/a/<id>), read through that source's own services. */
export default function SourceArtifact({ params }: RouteProps) {
  const { sources } = useServices();
  const st = useSources();
  const path = usePath();
  const id = params.source ?? "";
  const view = st.sources.find((v) => v.source.id === id);
  const scope = sources.scope(id);
  if (!st.enabled || !view)
    return (
      <p className="lib-msg" role="heading" aria-level={1}>
        {S.app.notFound(location.pathname)}
      </p>
    );
  if (!scope || view.status === "signed-out")
    return (
      <div className="lib-msg">
        <p>Sign in to {sourceNames(st).name(id)} to open this.</p>
        <Button onClick={() => void sources.full.signIn(id)}>Sign in again</Button>
      </div>
    );
  return (
    <SourceServices scope={scope}>
      <LoadingBoundary fallback={<p className="muted lib-msg">{S.app.loading}</p>}>
        {params.draft || path.endsWith("/edit") ? (
          <Editor key={`${id}/${params.id ?? params.draft}`} id={params.id} draftId={params.draft} />
        ) : (
          <ArtifactPage key={`${id}/${params.id}`} id={params.id ?? ""} />
        )}
      </LoadingBoundary>
    </SourceServices>
  );
}
