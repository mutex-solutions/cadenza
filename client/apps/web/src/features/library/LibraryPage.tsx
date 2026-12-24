import { Suspense } from "react";
import { lazy } from "../../app/lazy.ts";
import { S } from "@cadenza/strings";
import { Logo } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { useEnterList } from "../../app/rowKeys.ts";
import { AddressHint } from "./AddressHint.tsx";
import { FilterLine } from "./FilterLine.tsx";
import { GroupByMenu } from "./GroupByMenu.tsx";
import { LibraryList } from "./LibraryList.tsx";
import { LazyLibraryMenu as LibraryMenu } from "./LazyLibraryMenu.tsx";
import { NewPill } from "./NewPill.tsx";
import { RecentList } from "./RecentList.tsx";
import { ResultLine } from "./ResultLine.tsx";
import { SearchBox } from "./SearchBox.tsx";
import { useAllCounts } from "./allCounts.ts";
import { useLibrary } from "./useLibrary.ts";
import { useRecent } from "./useRecent.ts";
import { LazyAddMenu as AddMenu } from "../artifact/LazyAddMenu.tsx";
import { LazySourceBands as SourceBands, LazySourceList as SourceList, LazyWelcome } from "../sources/lazy.tsx";

// Share requests are rare: they load after the first screen, not with it.
const ShareRequests = lazy(() => import("../sharing/ShareRequests.tsx").then((m) => ({ default: m.ShareRequests })));

// The rows j and k step into from anywhere on the page: the library's, or Recently viewed.
const ROWS = ".lib-main [data-keylist] [data-row], .lib-main .recent a.row";
const ROW_FIRST = ".lib-main [data-keylist] [data-row][tabindex='0'], .lib-main .recent a.row";

/** The landing page: the full-page library. */
export default function LibraryPage() {
  const state = useLibrary();
  const counts = useAllCounts(state);
  const recent = useRecent();
  useEnterList(ROW_FIRST, ROWS);
  return (
    <div className="lib-page">
      <header className="lib-top">
        <Link to="/" className="brand">
          <Logo size={18} />
          {S.app.name}
        </Link>
        <span className="spacer" />
        <AddMenu />
        <LibraryMenu />
      </header>
      <main id="main" className="lib-main">
        <h1 className="lt">
          {S.library.title}
          {counts && <span className="lt-n">{counts.total}</span>}
        </h1>
        <div className="find-row">
          <SearchBox q={state.filters.q} loading={state.loading} />
          <GroupByMenu groupBy={state.groupBy} compact={false} />
        </div>
        <AddressHint q={state.filters.q} />
        <FilterLine state={state} compact={false} />
        {recent.showing ? (
          <RecentList compact={false} q={state.filters.q} />
        ) : (
          <>
            {!state.filters.q.trim() && (
              <Suspense fallback={null}>
                <ShareRequests />
              </Suspense>
            )}
            <ResultLine state={state} />
            <NewPill items={state.items} />
            <LazyWelcome empty={state.ready && (state.counts?.total ?? state.items.length) === 0} />
            <SourceList />
            <SourceBands compact={false} homeState={state} home={<LibraryList state={state} compact={false} />} />
          </>
        )}
      </main>
    </div>
  );
}
