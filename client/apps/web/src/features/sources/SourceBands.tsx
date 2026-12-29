import type { ReactNode } from "react";
import type { LibraryState } from "@cadenza/app-state/web";
import { useServices, useSync } from "../../app/services.tsx";
import { LibraryList } from "../library/LibraryList.tsx";
import { NeedsYouNews } from "../library/lazy.tsx";
import { useLibrary } from "../library/useLibrary.ts";
import { SourceBand } from "./SourceBand.tsx";
import { SourceServices } from "./SourceServices.tsx";
import { useSources } from "./useSources.ts";
import { isAway, type SourceView } from "./sourceModel.ts";

/** Asks for the rows, and connects again: until then the band would say that the server is away. */
function tryAgain(at?: { library: { reload(): Promise<void> }; sync: { reconnect(): void } }) {
  void at?.library.reload();
  at?.sync.reconnect();
}

/** One other source's rows, with its own services. */
function SourceRows(props: { compact: boolean; currentId?: string; shut: boolean }) {
  const state = useLibrary();
  return (
    <>
      <LibraryList state={state} {...props} banded />
      <NeedsYouNews state={state} currentId={props.currentId} />
    </>
  );
}

function OtherSource({ view, compact, currentId }: { view: SourceView; compact: boolean; currentId?: string }) {
  const { sources } = useServices();
  const scope = sources.scope(view.source.id);
  return (
    <SourceBand
      id={view.source.id}
      name={view.source.name}
      line={{ host: new URL(view.source.url).host, ...view }}
      onRetry={() => tryAgain(scope)}
    >
      {(shut) =>
        scope && (
          <SourceServices scope={scope}>
            <SourceRows compact={compact} currentId={currentId} shut={shut} />
          </SourceServices>
        )
      }
    </SourceBand>
  );
}

/** The library with several sources: each source's rows under its own band, each from its own server. */
export function SourceBands({
  home,
  homeState,
  compact,
  currentId,
  currentSource,
}: {
  /** This server's rows; when folded, only those that always show. */
  home: (shut: boolean, banded?: boolean) => ReactNode;
  homeState: LibraryState;
  compact: boolean;
  currentId?: string;
  /** The source of the artifact open beside the sidebar. */
  currentSource?: string;
}) {
  const st = useSources();
  const { homeLibrary, sync } = useServices();
  const away = useSync(isAway);
  if (!st.enabled || st.sources.length === 0) return <>{home(false)}</>;
  const showHome = st.only === null || st.only === "home";
  const homeLine = {
    host: location.host,
    mode: st.homeMode,
    status: away || homeState.error ? ("offline" as const) : ("ok" as const),
    needs: homeState.counts?.needs_you ?? 0,
    total: homeState.counts?.total ?? 0,
  };
  return (
    <>
      {showHome && (
        <SourceBand id="home" name={st.homeName} line={homeLine} onRetry={() => tryAgain({ library: homeLibrary, sync })}>
          {(shut) => home(shut, true)}
        </SourceBand>
      )}
      {st.sources
        .filter((v) => st.only === null || st.only === v.source.id)
        .map((v) => (
          <OtherSource key={v.source.id} view={v} compact={compact} currentId={currentSource === v.source.id ? currentId : undefined} />
        ))}
    </>
  );
}
