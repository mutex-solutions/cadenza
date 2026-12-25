/**
 * Share → Publish. The newest page anybody can open is the one in force: it is what Copy link copies and what Change
 * changes. Without one (or with `fresh`, from New page) the choices are for the page to come.
 */
import { useState } from "react";
import {
  choicesLine,
  endLine,
  pagePlace,
  pagesCount,
  Publisher,
  publicPages,
  publishPlaces,
  tellPeople,
  type PageChoices,
  type PeopleList,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { copyText } from "../../app/clipboard.ts";
import { shareDestPref, syncNewCopiesPref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";
import { ByHand } from "./ByHand.tsx";
import { Cell } from "./Cell.tsx";
import { ChangeNewPage, ChangePage } from "./ChangePage.tsx";
import { ConnectRow } from "./ConnectRow.tsx";
import { PeopleForm } from "./PeopleForm.tsx";
import type { Shared } from "./shared.ts";
import { useHostCan } from "./useHostCan.ts";
import { useSending } from "./useSending.ts";

export function PublishPane({
  what,
  here,
  data,
  fresh = false,
  onPages,
}: {
  what: Shared;
  here: ShareSource;
  data: ShareCopies;
  /** Another page, whatever there is. */
  fresh?: boolean;
  onPages: () => void;
}) {
  const { client } = useServices();
  const { id, version, latest, note, reload } = what;
  const pages = publicPages(data.copies);
  const { places, connect } = publishPlaces(here, data.hosts);
  // The page in force. One just made here counts before the list has it: a second press must not make another.
  const [made, setMade] = useState<{ copy: SentCopy; before: ShareCopies }>();
  const reached = pages.active.filter((c) => !pagePlace(c, here, data.hosts).disconnected);
  const page = made?.before === data ? made.copy : (reached.find((c) => c.id === made?.copy.id) ?? (fresh ? undefined : reached[0]));
  const [choices, setChoices] = useState<PageChoices>(() => ({
    hostId: (places.find((p) => p.address === shareDestPref.get()) ?? places[0])?.hostId ?? "",
    name: "",
    days: 0,
    sync: syncNewCopiesPref.get(),
  }));
  const place = places.find((p) => p.hostId === choices.hostId) ?? places[0];
  const older = version !== undefined && latest !== undefined && version < latest;
  const wanted: PageChoices = { ...choices, hostId: place?.hostId ?? "", sync: choices.sync && !older };
  const { can } = useHostCan(page ? page.host_id : place?.hostId);
  const [publisher] = useState(() => new Publisher(client));
  const [changing, setChanging] = useState(false);
  const [copied, setCopied] = useState<{ link: string; ok: boolean }>();

  /** The page in force, made now when there is none. */
  const ready = async (): Promise<SentCopy> => {
    if (page) return page;
    try {
      const out = await publisher.publish(id, wanted, version, latest);
      setMade({ copy: out, before: data });
      if (place) shareDestPref.set(place.address);
      return out;
    } finally {
      reload();
    }
  };
  const copy = useAction(async () => {
    const { link = "" } = await ready();
    setCopied({ link, ok: await copyText(link) });
  });
  const update = useAction(async (c: SentCopy) => {
    await client.call("copy-update", { params: { id: c.id } });
    reload();
  });
  const tell = useAction(async (people: PeopleList) => tellPeople(client, people, (await ready()).id));
  const sending = useSending((people) => tell.run(people), reload);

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
        {list}
      </>
    );

  const isCopied = copied?.ok && copied.link === page?.link;
  const words = page
    ? {
        line: endLine(page.ends_at),
        more: `on ${pagePlace(page, here, data.hosts).name} · Keep up to date is ${page.sync === "auto" ? "on" : "off"}`,
      }
    : choicesLine(wanted, place ?? { hostId: "", name: here.name, address: "" });
  const change = (
    <div className="cell-g">
      <Cell line={words.line} more={words.more}>
        <Button variant="link" aria-label="Change the end and more" onClick={() => setChanging(true)}>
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
          <Cell
            line={`${page.name ? `“${page.name}” · version` : "Version"} ${page.version} is public`}
            more={`Anybody with the address reads it.${page.behind > 0 ? ` You are at version ${page.version + page.behind}.` : ""}`}
          >
            {page.behind > 0 && (
              <Button variant="pri" small busy={update.busy} onClick={() => void update.run(page)}>
                Update
              </Button>
            )}
          </Cell>
        </div>
      ) : (
        <p className="dlg-hint">
          A public page of {version ? `version ${version}` : "the newest version"}. Anybody with the address reads it, without an account.
          {note ? ` ${note}` : ""}
        </p>
      )}
      {telling ? (
        <PeopleForm
          sending={sending}
          label="Tell people: email or @handle"
          tell
          lately={here.mode === "public"}
          beside={copyButton}
          disabled={copy.busy}
          verb={page ? undefined : "Publish and send"}
        >
          {change}
        </PeopleForm>
      ) : (
        <>
          {change}
          <div className="share-two">{copyButton}</div>
        </>
      )}
      <span className="sr-only" role="status">
        {isCopied ? "The link is copied." : ""}
      </span>
      {copied && !copied.ok && copied.link === page?.link && <ByHand link={copied.link} />}
      <ErrorText error={copy.error ?? update.error ?? tell.error} />
      {list}
      {changing &&
        (page ? (
          <ChangePage page={page} onChanged={reload} onClose={() => setChanging(false)} />
        ) : (
          <ChangeNewPage
            choices={wanted}
            places={places}
            connect={connect}
            older={older}
            onConnected={reload}
            onDone={setChoices}
            onClose={() => setChanging(false)}
          />
        ))}
    </>
  );
}
