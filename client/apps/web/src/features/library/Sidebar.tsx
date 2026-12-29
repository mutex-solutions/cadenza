import { useFeature } from "../../app/useFeature.ts";
import { S } from "@cadenza/strings";
import { StartIcon } from "@cadenza/ui-web";
import { sidebarPref } from "../../app/prefs.ts";
import { Link, usePath } from "../../app/router.tsx";
import { AddMenu } from "../artifact/AddMenu.tsx";
import { AddressHint } from "./AddressHint.tsx";
import { FilterLine } from "./FilterLine.tsx";
import { LibraryList } from "./LibraryList.tsx";
import { LibraryMenu } from "./LibraryMenu.tsx";
import { GroupByMenu, NeedsYouNews, NewPill, RecentList } from "./lazy.tsx";
import { ResultLine } from "./ResultLine.tsx";
import { SearchBox } from "./SearchBox.tsx";
import { useLibrary } from "./useLibrary.ts";
import { useRecent } from "./useRecent.ts";
import { LazySourceBands as SourceBands, LazySourceList as SourceList } from "../sources/lazy.tsx";

/** The sidebar beside an artifact: compact rows with the same search and filters as the full page. */
export function Sidebar({ currentId, currentSource }: { currentId?: string; currentSource?: string }) {
  const templates = useFeature("templates");
  const path = usePath();
  const state = useLibrary();
  const homeId = currentSource ? undefined : currentId;
  const need = state.counts?.needs_you ?? 0;
  const recent = useRecent();
  return (
    <aside className="sidebar" aria-label={S.sidebar.name}>
      <div className="side-h">
        <button
          type="button"
          className="ibtn"
          aria-label={S.sidebar.hide}
          title={`${S.sidebar.hide} · shift L`}
          onClick={() => sidebarPref.set(false)}
        >
          <StartIcon name="panel" size={18} />
        </button>
        <Link to="/" className="side-title">
          {S.library.title}
          {need > 0 && (
            <b className="cnt" aria-label={`${need} need you`}>
              {need}
            </b>
          )}
        </Link>
        <span className="spacer" />
        <AddMenu />
        <LibraryMenu />
      </div>
      <div className="side-tools">
        <div className="find-row">
          <SearchBox q={state.filters.q} loading={state.loading} />
          <GroupByMenu groupBy={state.groupBy} compact />
        </div>
        {templates && (
          <Link className="side-link" to="/templates" aria-current={path.startsWith("/templates") ? "page" : undefined}>
            <StartIcon name="grid" size={16} />
            Templates
          </Link>
        )}
        <AddressHint q={state.filters.q} />
        <FilterLine state={state} compact />
        {!recent.showing && <ResultLine state={state} />}
      </div>
      {!recent.showing && <SourceList />}
      <div className="side-list">
        {recent.showing ? (
          <RecentList compact q={state.filters.q} />
        ) : (
          <>
            <NewPill state={state} />
            <SourceBands
              compact
              homeState={state}
              currentId={currentId}
              currentSource={currentSource}
              home={(shut, banded) => (
                <>
                  <LibraryList state={state} compact currentId={homeId} shut={shut} banded={banded} />
                  <NeedsYouNews state={state} currentId={homeId} />
                </>
              )}
            />
          </>
        )}
      </div>
    </aside>
  );
}
