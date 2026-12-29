/** Share: one place to give an artifact away, as a copy sent to people or as a public page, and to see what is out. */
import { serverNow } from "@cadenza/app-transport";
import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  copiesTitle,
  finishFirst,
  nobodyToSend,
  pagePlace,
  pageTitle,
  personCopies,
  unanswered,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import { Dialog, ErrorText, Segmented } from "@cadenza/ui-web";
import { S } from "@cadenza/strings";
import { shareTabPref } from "../../app/prefs.ts";
import { SaysLost } from "./original/ActionError.tsx";
import { isOriginal, originalPlace, type OriginalAt } from "./original/originalPlace.tsx";
import { SharePane, useShareDraft } from "./original/SharePane.tsx";
import type { Sharing } from "./original/useSharing.ts";
import { Alone } from "./Alone.tsx";
import { PagesView } from "./PagesView.tsx";
import { PageView } from "./PageView.tsx";
import { PersonCopyCard } from "./PersonCopyCard.tsx";
import { PublishPane } from "./PublishPane.tsx";
import { SendPane } from "./SendPane.tsx";
import type { Shared } from "./shared.ts";
import { useNewPage } from "./useNewPage.ts";
import { useVia } from "./useVia.ts";

type View = { at: "give" } | { at: "new" } | { at: "copies" } | { at: "pages" } | { at: "page"; id: string } | OriginalAt;

const TABS = [
  { value: "copy", label: "Send a copy" },
  { value: "publish", label: "Publish" },
] as const;
const WITH_SHARE = [{ value: "share", label: S.shareOriginal.tab }, ...TABS] as const;

export function ShareSheet({
  what,
  here,
  data,
  sharing,
  error,
  onClose,
}: {
  what: Shared;
  here: ShareSource;
  data: ShareCopies;
  /** Who can see the artifact itself; its data is null on a server that can't share it, and undefined when it can't be read. */
  sharing: Sharing;
  error: unknown;
  onClose: () => void;
}) {
  const draft = useShareDraft(what, here, sharing);
  // Where things go is kept here: a pane is taken down with each look at another one.
  const via = useVia(here, data.hosts);
  const newPage = useNewPage(here, data.hosts);
  const own = sharing.data;
  const can = own !== null;
  // At home nobody else can come to it, so Share starts on what works there, whatever was open last.
  const lets = can && here.mode === "public";
  const [last] = useState(() => shareTabPref.get());
  const [pressed, setPressed] = useState<typeof last | "publish">("");
  const chosen = pressed || last;
  const tab = !chosen || (chosen === "share" && !(pressed ? can : lets)) ? (lets ? "share" : "copy") : chosen;
  // Pages and copies are reached from Share and from Who can see it, and lead back there.
  const [viaWho, setViaWho] = useState(false);
  const [view, setView] = useState<View>({ at: what.showPeople ? "who" : "give" });
  // What was pressed is gone with its view: the new one starts at its top, and the keyboard goes on there.
  const body = useRef<HTMLDivElement>(null);
  const seen = useRef(view);
  useEffect(() => {
    if (seen.current !== view) {
      body.current?.focus();
      body.current?.closest(".dlg-b")?.scrollTo?.(0, 0);
    }
    seen.current = view;
  }, [view]);
  // A page or a link can end while this is open: drawn again then, so nothing calls it public or active any more.
  const [drawn, draw] = useState(0);
  const nextEnd = Math.min(...[...data.copies, ...(own?.links ?? [])].map((c) => c.ends_at || Infinity).filter((at) => at > serverNow()));
  useEffect(() => {
    if (nextEnd === Infinity) return;
    // A day at most: a timer can't wait for months.
    const timer = setTimeout(() => draw((n) => n + 1), Math.min(nextEnd - serverNow() + 1, 86_400_000));
    return () => clearTimeout(timer);
  }, [nextEnd, drawn]);
  const give = () => {
    setViaWho(false);
    setView({ at: "give" });
  };
  const from = viaWho ? () => setView({ at: "who" }) : give;
  const pages = () => setView({ at: "pages" });
  // A view with buttons of its own says what went wrong in one place, also when the list can't be read.
  const hasPages = data.copies.some((c) => c.audience === "public" && c.state !== "removed");
  const first = view.at === "give" ? ` share-first${hasPages ? " has-pages" : ""}${lets ? " has-share" : ""}` : "";
  const shell = (title: string, content: ReactNode, onBack?: () => void, says = false) => (
    <Dialog className={`share-dlg share-sheet share-came${first}`} title={title} onBack={onBack} onClose={onClose}>
      <div ref={body} className="share-view" tabIndex={-1}>
        {content}
        {!says && <ErrorText error={error} />}
      </div>
    </Dialog>
  );
  // Without an answer both lists fail alike: said once, and tried again together.
  const lost = [sharing.error, error].find(unanswered);
  const notice = (
    <ErrorText
      error={lost ?? sharing.error}
      onRetry={() => {
        sharing.reload();
        if (lost) what.reload();
      }}
    />
  );
  const page = view.at === "page" ? data.copies.find((c) => c.id === view.id && c.state !== "removed") : undefined;
  if (page) {
    const place = pagePlace(page, here, data.hosts);
    return shell(
      pageTitle(page, place),
      <PageView
        page={page}
        place={place}
        here={here}
        waits={!!finishFirst(page, data.copies)}
        error={error}
        onMoved={what.put}
        onChanged={what.reload}
        onGone={pages}
      />,
      pages,
      true,
    );
  }
  if (!own && view.at === "who") return shell(S.shareOriginal.who, notice, undefined, !!lost);
  if (own && isOriginal(view)) {
    const out = (at: "pages" | "copies") => () => {
      setViaWho(true);
      setView({ at });
    };
    const place = originalPlace(view, {
      what,
      sharing,
      data: own,
      copies: data.copies,
      go: setView,
      onClose,
      onGive: give,
      onPages: out("pages"),
      onCopies: out("copies"),
    });
    const content = (
      <SaysLost value={!!lost}>
        {place.content}
        {notice}
      </SaysLost>
    );
    return shell(place.title, content, place.back, unanswered(error));
  }
  switch (view.at) {
    case "copies":
      return shell(
        copiesTitle(data.copies),
        <ul className="share-list" aria-label="Copies people have">
          {personCopies(data.copies).map((c) => (
            <PersonCopyCard key={c.id} copy={c} here={here} hosts={data.hosts} onChanged={what.reload} />
          ))}
        </ul>,
        from,
      );
    case "new":
      return shell(
        "New page",
        <PublishPane fresh what={what} here={here} data={data} next={newPage} error={error} onPages={pages} />,
        pages,
        true,
      );
    // A page that was unpublished elsewhere while it was open leads back to the list.
    case "page":
    case "pages":
      return shell(
        "Public pages",
        <PagesView here={here} data={data} onOpen={(id) => setView({ at: "page", id })} onNew={() => setView({ at: "new" })} />,
        from,
      );
    default:
      return shell(
        what.title,
        <>
          <Segmented
            label="Sharing options"
            options={can ? WITH_SHARE : TABS}
            value={tab}
            onChange={(next) => {
              setPressed(next);
              // One press there makes it public: that tab opens only when it is pressed.
              if (next !== "publish") shareTabPref.set(next);
            }}
          />
          {tab === "share" ? (
            <SaysLost value={lets && !!lost}>
              {lets && own && (
                <SharePane
                  draft={draft}
                  what={what}
                  given={data}
                  data={own}
                  sharing={sharing}
                  notice={notice}
                  onWho={() => setView({ at: "who" })}
                  onLook={onClose}
                />
              )}
              {lets ? (
                !own && notice
              ) : nobodyToSend(here, data.hosts) ? (
                <Alone here={here} hosts={data.hosts} onConnected={what.reload} />
              ) : (
                <p className="dlg-hint">{S.shareOriginal.local(here.name)}</p>
              )}
            </SaysLost>
          ) : tab === "copy" ? (
            <>
              <ErrorText error={error} />
              <SendPane allowLinks={!!own} what={what} here={here} data={data} via={via} onCopies={() => setView({ at: "copies" })} />
            </>
          ) : (
            <PublishPane what={what} here={here} data={data} next={newPage} error={error} onPages={pages} />
          )}
        </>,
        undefined,
        tab !== "share" || (lets && unanswered(error)),
      );
  }
}
