import { lazy, Suspense } from "react";
import { S } from "@cadenza/strings";
import { Logo } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { FilterLine } from "./FilterLine.tsx";
import { GroupByMenu } from "./GroupByMenu.tsx";
import { LibraryList } from "./LibraryList.tsx";
import { LazyLibraryMenu as LibraryMenu } from "./LazyLibraryMenu.tsx";
import { NewPill } from "./NewPill.tsx";
import { ResultLine } from "./ResultLine.tsx";
import { SearchBox } from "./SearchBox.tsx";
import { useAllCounts } from "./allCounts.ts";
import { useLibrary } from "./useLibrary.ts";
import { LazyAddMenu as AddMenu } from "../artifact/LazyAddMenu.tsx";
import { LazySourceBands as SourceBands, LazySourceList as SourceList, LazyWelcome } from "../sources/lazy.tsx";

// Share requests are rare: they load after the first screen, not with it.
const ShareRequests = lazy(() => import("../sharing/ShareRequests.tsx").then((m) => ({ default: m.ShareRequests })));

/**
 * The landing page: the full-page library (ADR-0007, plan 5.1). Title with
 * the count, one search box with Group by, one filter line, the result line
 * while filtering, share requests waiting for an answer, then Starred, Yours and each machine's sessions.
 */
export default function LibraryPage() {
  const state = useLibrary();
  const counts = useAllCounts(state);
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
          <SearchBox q={state.filters.q} />
          <GroupByMenu groupBy={state.groupBy} compact={false} />
        </div>
        <FilterLine state={state} compact={false} />
        <Suspense fallback={null}>
          <ShareRequests />
        </Suspense>
        <ResultLine state={state} />
        <NewPill items={state.items} />
        <LazyWelcome empty={state.ready && (state.counts?.total ?? state.items.length) === 0} />
        <SourceList />
        <SourceBands compact={false} homeState={state} home={<LibraryList state={state} compact={false} />} />
      </main>
    </div>
  );
}
