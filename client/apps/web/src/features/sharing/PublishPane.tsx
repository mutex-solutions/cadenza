/**
 * Share → Publish. The newest page anybody can open is the one in force: it is what Copy link copies and what Change
 * changes. Without one (or with `fresh`, from New page) the choices are for the page to come.
 */
import { useReducer, useState } from "react";
import {
  addressOf,
  choicesLine,
  endLine,
  holdsLine,
  inForceLine,
  limitLine,
  pagePlace,
  pagesCount,
  pageState,
  Publisher,
  publicPages,
  publishPlaces,
  tellPeople,
  type NameLine,
  type PageChoices,
  type PeopleList,
  type PublishPlace,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { copyText } from "../../app/clipboard.ts";
import { shareDestPref, syncNewCopiesPref } from "../../app/prefs.ts";
import { picturesStored } from "../../app/drawnPictures.ts";
import { useServices } from "../../app/services.tsx";
import { ByHand } from "./ByHand.tsx";
import { Cell } from "./Cell.tsx";
import { ChangeNewPage, ChangePage } from "./ChangePage.tsx";
import { ConnectRow } from "./ConnectRow.tsx";
import { PeopleForm } from "./PeopleForm.tsx";
import type { Shared } from "./shared.ts";
import { useHostCan } from "./useHostCan.ts";
import { useSending } from "./useSending.ts";

const open = (c: SentCopy): boolean => pageState(c) === "active";

export function PublishPane({
  what,
  here,
  data,
  error: unread,
  fresh = false,
  onPages,
}: {
  what: Shared;
  here: ShareSource;
  data: ShareCopies;
  /** Why the list can't be read. */
  error: unknown;
  /** Another page, whatever there is. */
  fresh?: boolean;
  onPages: () => void;
}) {
  const { client } = useServices();
  const { id, version, latest, note, reload } = what;
  const pages = publicPages(data.copies);
  const { places, connect } = publishPlaces(here, data.hosts);
  // The page in force. One just made here counts before the list has it: a second press must not make another.
  const [made, setMade] = useState<{ copy: SentCopy; before: ShareCopies; place?: PublishPlace }>();
  const reached = pages.active.filter((c) => !pagePlace(c, here, data.hosts).disconnected);
  const justMade = made?.before === data && open(made.copy) ? made : undefined;
  const page = justMade?.copy ?? reached.find((c) => c.id === made?.copy.id) ?? (fresh ? undefined : reached[0]);
  const [, draw] = useReducer((n: number) => n + 1, 0);
  const [choices, setChoices] = useState<PageChoices>(() => ({
    hostId: (places.find((p) => p.address === shareDestPref.get()) ?? places[0])?.hostId ?? "",
    name: "",
    days: 0,
    sync: syncNewCopiesPref.get(),
  }));
  const place = places.find((p) => p.hostId === choices.hostId) ?? places[0];
  const older = version !== undefined && latest !== undefined && version < latest;
  const wanted: PageChoices = { ...choices, hostId: place?.hostId ?? "", sync: choices.sync && !older };
  // Until the hosts arrive, use the place we published to. This server's public address may differ from this tab's.
  const at = justMade?.place ?? (page ? pagePlace(page, here, data.hosts) : place);
  const { can } = useHostCan(page ? page.host_id : place?.hostId, at?.here);
  const [publisher] = useState(() => new Publisher(client));
  // What Change was opened for. Another page can come meanwhile, and must not get what was chosen for this one.
  const [changing, setChanging] = useState<{ page?: SentCopy }>();
  const [copied, setCopied] = useState<{ link: string; ok: boolean }>();

  /** The page on screen ended since it was drawn: it is drawn again, and the next press is for what is there then. */
  const over = (): boolean => {
    if (!page || open(page)) return false;
    draw();
    return true;
  };
  /** The page in force, made now when there is none. */
  const ready = async (): Promise<SentCopy> => {
    if (page) return page;
    try {
      await picturesStored();
      const out = await publisher.publish(id, wanted, version, latest);
      setMade({ copy: out, before: data, place });
      if (place) shareDestPref.set(place.address);
      return out;
    } finally {
      reload();
    }
  };
  const copy = useAction(async () => {
    if (over()) return;
    const { link = "" } = await ready();
    setCopied({ link, ok: await copyText(link) });
  });
  const update = useAction(async (c: SentCopy) => {
    await client.call("copy-update", { params: { id: c.id } });
    reload();
  });
  // This source has a row of its own once it holds a page; the people and your @name on it are the ones from here.
  const hostId = at?.here ? "" : ((page ? page.host_id : place?.hostId) ?? "");
  const tell = useAction(async (people: PeopleList, line: NameLine) =>
    over() ? undefined : tellPeople(client, people, { page: async () => (await ready()).id, hostId, line }),
  );
  const sending = useSending((people, line) => tell.run(people, line), reload, {
    at: at?.here ? "" : (at?.address ?? ""),
    name: at?.name ?? here.name,
    host: hostId,
    chosen: choices.hostId,
  });

  /** Unpublished meanwhile, there is nothing left to change. */
  const still = (c: SentCopy): boolean => c.id === page?.id || data.copies.some((x) => x.id === c.id && x.state !== "removed");
  const list = !fresh && (pages.active.length > 0 || pages.shut.length > 0) && (
    <div className="cell-g">
      <Cell line="Public pages" more={pagesCount(pages)} onOpen={onPages} />
    </div>
  );
  if (!page && !place)
    return (
      <>
        <ul className="share-list">
          {connect.map((r) => (
            <ConnectRow key={r.hosted ? "hosted" : "another"} row={r} onConnected={reload} />
          ))}
        </ul>
        <ErrorText error={unread} />
        {list}
      </>
    );

  const isCopied = copied?.ok && copied.link === page?.link;
  const words = page
    ? {
        line: endLine(page.ends_at),
        more: holdsLine({ place: places.length > 1 ? pagePlace(page, here, data.hosts).name : "", sync: page.sync === "auto" }),
      }
    : choicesLine(wanted, places.length > 1 ? place : undefined);
  const change = (
    <div className="cell-g">
      <Cell line={words.line} more={words.more}>
        <Button variant="link" aria-label="Change the end and more" onClick={() => setChanging({ page })}>
          Change
        </Button>
      </Cell>
    </div>
  );
  const telling = data.give && !!can?.tell;
  const copyButton = (
    <Button variant={telling ? "sec" : "pri"} busy={copy.busy} disabled={sending.busy} onClick={() => void copy.run()}>
      {isCopied ? "Copied" : page ? "Copy link" : "Publish and copy link"}
    </Button>
  );
  return (
    <>
      {page ? (
        <div className="cell-g">
          <Cell line={`Version ${page.version} is public`} more={inForceLine(page)}>
            {page.behind > 0 && (
              <Button variant="pri" small busy={update.busy} onClick={() => void update.run(page)}>
                Update
              </Button>
            )}
          </Cell>
        </div>
      ) : (
        <p className="dlg-hint">
          Anyone with the link can view {version ? `version ${version}` : "the newest version"} without signing in.
          {note ? ` ${note}` : ""}
        </p>
      )}
      {telling ? (
        <PeopleForm
          sending={sending}
          here={addressOf(here.url)}
          tell
          lately={here.mode === "public" && !!at?.here}
          limit={limitLine(sending.people, at?.here ? "" : (at?.address ?? ""), data.left)}
          beside={copyButton}
          disabled={copy.busy}
          verb={page ? undefined : "Publish and send"}
        >
          {change}
        </PeopleForm>
      ) : (
        <>
          {change}
          <div className="share-two" data-long={page ? undefined : ""}>
            {copyButton}
          </div>
        </>
      )}
      <span className="sr-only" role="status">
        {isCopied ? "The link is copied." : ""}
      </span>
      {copied && !copied.ok && copied.link === page?.link && <ByHand link={copied.link} />}
      <ErrorText error={copy.error ?? update.error ?? tell.error ?? unread} />
      {list}
      {changing &&
        (changing.page ? (
          still(changing.page) && <ChangePage page={changing.page} onChanged={reload} onClose={() => setChanging(undefined)} />
        ) : (
          <ChangeNewPage choices={wanted} places={places} older={older} onDone={setChoices} onClose={() => setChanging(undefined)} />
        ))}
    </>
  );
}
