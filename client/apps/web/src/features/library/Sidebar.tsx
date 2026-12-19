import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { sidebarPref } from "../../app/prefs.ts";
import { Link } from "../../app/router.tsx";
import { LazyAddMenu as AddMenu } from "../artifact/LazyAddMenu.tsx";
import { FilterLine } from "./FilterLine.tsx";
import { GroupByMenu } from "./GroupByMenu.tsx";
import { LibraryList } from "./LibraryList.tsx";
import { LazyLibraryMenu as LibraryMenu } from "./LazyLibraryMenu.tsx";
import { ResultLine } from "./ResultLine.tsx";
import { SearchBox } from "./SearchBox.tsx";
import { useLibrary } from "./useLibrary.ts";
import { LazySourceBands as SourceBands, LazySourceList as SourceList } from "../sources/lazy.tsx";

/**
 * The one sidebar beside an artifact (plan 5.2): compact one-line rows, the
 * same search and filters as the full page. Its header is the sidebar icon
 * and "Library N" (what needs you), which opens the full-page library.
 */
export function Sidebar({ currentId, currentSource }: { currentId?: string; currentSource?: string }) {
  const state = useLibrary();
  const need = state.counts?.needs_you ?? 0;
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
          <Icon name="panel" size={18} />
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
          <SearchBox q={state.filters.q} />
          <GroupByMenu groupBy={state.groupBy} compact />
        </div>
        <FilterLine state={state} compact />
        <ResultLine state={state} />
      </div>
      <SourceList />
      <div className="side-list">
        <SourceBands
          compact
          homeState={state}
          currentId={currentId}
          currentSource={currentSource}
          home={<LibraryList state={state} compact currentId={currentSource ? undefined : currentId} />}
        />
      </div>
    </aside>
  );
}
