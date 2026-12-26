/** Share: one place to give an artifact away, as a copy sent to people or as a public page, and to see what is out. */
import { useEffect, useRef, useState, type ReactNode } from "react";
import { finishFirst, pagePlace, pageTitle, personCopies, type ShareCopies, type ShareSource } from "@cadenza/app-state";
import { Dialog, ErrorText, Segmented } from "@cadenza/ui-web";
import { shareTabPref } from "../../app/prefs.ts";
import { OwnLink } from "./OwnLink.tsx";
import { PagesView } from "./PagesView.tsx";
import { PageView } from "./PageView.tsx";
import { PersonCopyCard } from "./PersonCopyCard.tsx";
import { PublishPane } from "./PublishPane.tsx";
import { SendPane } from "./SendPane.tsx";
import type { Shared } from "./shared.ts";

type View = { at: "give" } | { at: "new" } | { at: "copies" } | { at: "pages" } | { at: "page"; id: string };

const TABS = [
  { value: "copy", label: "Send a copy" },
  { value: "publish", label: "Publish" },
] as const;

export function ShareSheet({
  what,
  here,
  data,
  error,
  onClose,
}: {
  what: Shared;
  here: ShareSource;
  data: ShareCopies;
  error: unknown;
  onClose: () => void;
}) {
  const [tab, setTab] = useState(() => shareTabPref.get());
  const [view, setView] = useState<View>({ at: "give" });
  // What was pressed is gone with its view: the keyboard goes on at the top of the new one.
  const body = useRef<HTMLDivElement>(null);
  const seen = useRef(view);
  useEffect(() => {
    if (seen.current !== view) body.current?.focus();
    seen.current = view;
  }, [view]);
  // A page can end while this is open: drawn again then, so nothing calls it public any more.
  const [drawn, draw] = useState(0);
  const nextEnd = Math.min(...data.copies.map((c) => c.ends_at || Infinity).filter((at) => at > Date.now()));
  useEffect(() => {
    if (nextEnd === Infinity) return;
    // A day at most: a timer can't wait for months.
    const timer = setTimeout(() => draw((n) => n + 1), Math.min(nextEnd - Date.now() + 1, 86_400_000));
    return () => clearTimeout(timer);
  }, [nextEnd, drawn]);
  const give = () => setView({ at: "give" });
  const pages = () => setView({ at: "pages" });
  // A view with buttons of its own says what went wrong in one place, also when the list can't be read.
  const hasPages = data.copies.some((c) => c.audience === "public" && c.state !== "removed");
  const first = view.at === "give" ? ` share-first${hasPages ? " has-pages" : ""}` : "";
  const shell = (title: string, content: ReactNode, onBack?: () => void, says = false) => (
    <Dialog className={`share-dlg share-sheet${first}`} title={title} onBack={onBack} onClose={onClose}>
      <div ref={body} className="share-view" tabIndex={-1}>
        {content}
        {!says && <ErrorText error={error} />}
      </div>
    </Dialog>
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
  switch (view.at) {
    case "copies":
      return shell(
        "Copies sent",
        <ul className="share-list" aria-label="Copies people have">
          {personCopies(data.copies).map((c) => (
            <PersonCopyCard key={c.id} copy={c} here={here} hosts={data.hosts} onChanged={what.reload} />
          ))}
        </ul>,
        give,
      );
    case "new":
      return shell("New page", <PublishPane fresh what={what} here={here} data={data} error={error} onPages={pages} />, pages, true);
    // A page that was unpublished elsewhere while it was open leads back to the list.
    case "page":
    case "pages":
      return shell(
        "Public pages",
        <PagesView here={here} data={data} onOpen={(id) => setView({ at: "page", id })} onNew={() => setView({ at: "new" })} />,
        give,
      );
    case "give":
      return shell(
        what.title,
        <>
          <Segmented
            label="How to give it"
            options={TABS}
            value={tab}
            onChange={(next) => {
              setTab(next);
              shareTabPref.set(next);
            }}
          />
          {tab === "copy" ? (
            <>
              <ErrorText error={error} />
              <SendPane what={what} here={here} data={data} onCopies={() => setView({ at: "copies" })} />
              <OwnLink link={what.link} here={here} />
            </>
          ) : (
            <PublishPane what={what} here={here} data={data} error={error} onPages={pages} />
          )}
        </>,
        undefined,
        true,
      );
  }
}
