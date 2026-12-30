import { Suspense, useEffect } from "react";
import { lazy } from "../../app/lazy.ts";
import { byItself } from "../../app/staleChunks.ts";
import { S } from "@cadenza/strings";
import { Logo } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { useEnterList } from "../../app/enterList.ts";
import { firstScreenShows, useFirstScreen } from "../../app/firstScreen.ts";
import { AddressHint } from "./AddressHint.tsx";
import { FilterLine } from "./FilterLine.tsx";
import { LibraryList } from "./LibraryList.tsx";
import { LibraryMenu } from "./LibraryMenu.tsx";
import { GroupByMenu, LibraryKeys, NeedsYouNews, NewPill, RecentList } from "./lazy.tsx";
import { ResultLine } from "./ResultLine.tsx";
import { SearchBox } from "./SearchBox.tsx";
import { useAboveRows } from "./aboveRows.ts";
import { useAllCounts } from "./allCounts.ts";
import { useLibrary } from "./useLibrary.ts";
import { useRecent } from "./useRecent.ts";
import { useSearchAddress } from "./useSearchAddress.ts";
import { AddMenu } from "../artifact/AddMenu.tsx";
import { fetchArtifactPage } from "../artifact/routes.tsx";
import { LazySourceBands as SourceBands, LazySourceList as SourceList, LazyWelcome } from "../sources/lazy.tsx";

// The notice after an update is rare: it loads after the first screen, not with it.
const AccountUsage = lazy(() => import("../../app/AccountUsage.tsx"), byItself());
const AgentPublishNotice = lazy(
  () => import("../sharing/AgentPublishNotice.tsx").then((m) => ({ default: m.AgentPublishNotice })),
  byItself(),
);

// The rows j and k step into from anywhere on the page: the library's, or Recently viewed.
const ROWS = ".lib-main [data-keylist] [data-row], .lib-main .recent a.row";
const ROW_FIRST = ".lib-main [data-keylist] [data-row][tabindex='0'], .lib-main .recent a.row";

/** The landing page: the full-page library. */
export default function LibraryPage() {
  useSearchAddress();
  const state = useLibrary();
  const counts = useAllCounts(state);
  const recent = useRecent();
  const showsRequests = !recent.showing && !state.filters.q.trim() && !state.filters.also.includes("archived");
  const { waiting, Requests, Devices, fresh, devices } = useAboveRows(showsRequests);
  const later = useFirstScreen();
  const shows = recent.showing || (state.ready && !waiting);
  useEffect(() => {
    if (shows) firstScreenShows(fetchArtifactPage);
  }, [shows]);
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
        <Suspense fallback={null}>{later && <AccountUsage brief refresh={state.counts?.total ?? state.items.length} />}</Suspense>
        {recent.showing ? (
          <RecentList compact={false} q={state.filters.q} />
        ) : (
          <>
            <ResultLine state={state} />
            {showsRequests && (
              <>
                {Devices && <Devices known={devices} />}
                {Requests && <Requests known={fresh} />}
                <LibraryKeys />
                <Suspense fallback={null}>{later && <AgentPublishNotice />}</Suspense>
              </>
            )}
            <NewPill state={state} />
            {waiting && <p className="muted lib-msg lib-wait">{S.app.loading}</p>}
            <LazyWelcome empty={state.ready && !state.error && (state.counts?.total ?? state.items.length) === 0} />
            <SourceList />
            <SourceBands
              compact={false}
              homeState={state}
              home={(shut, banded) => (
                <>
                  <LibraryList state={state} compact={false} shut={shut} banded={banded} />
                  <NeedsYouNews state={state} />
                </>
              )}
            />
          </>
        )}
      </main>
    </div>
  );
}
