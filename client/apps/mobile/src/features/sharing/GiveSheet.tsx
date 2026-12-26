/**
 * Share: give away a copy of the version on screen. Send a copy goes to people, Publish makes a page anybody can open.
 * What is one tap further (the choices, the copies sent, the public pages, one page) is a step in this same sheet.
 */
import { useState } from "react";
import {
  newCopySync,
  pagePlace,
  PeopleList,
  publicPages,
  Publisher,
  publishPlaces,
  readRecipient,
  type PageChoices,
} from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { useShareDest } from "../../native/shareDest";
import { useSyncNewCopies } from "../../native/syncNewCopies";
import { Note } from "../../ui/Note";
import { Segmented } from "../../ui/Segmented";
import { Sheet } from "../../ui/Sheet";
import { CopiesSent } from "./CopiesSent";
import type { GiveProps } from "./give";
import { NewPageChoices } from "./NewPageChoices";
import { OnePage } from "./OnePage";
import { OwnLink } from "./OwnLink";
import { PublicPages } from "./PublicPages";
import { PublishTab } from "./PublishTab";
import { SaidLine } from "./SaidLine";
import { SendCopyTab } from "./SendCopyTab";
import { useDoubtHandles } from "./useDoubtHandles";
import { useMade } from "./useMade";
import { useNextEnd } from "./useNextEnd";
import { useVia } from "./useVia";

const TABS = [
  { value: "copy", label: "Send a copy" },
  { value: "publish", label: "Publish" },
] as const;

type Step =
  | { at: "give" }
  | { at: "copies" }
  | { at: "pages" }
  | { at: "new" }
  | { at: "choices"; from: "give" | "new" }
  | { at: "page"; id: string; changing?: boolean };

interface GiveSheetProps extends GiveProps {
  title: string;
  note?: string;
  linkQuery?: string;
  error: string;
  /** What the last press did. */
  said: string;
  onConnected: () => void;
  onClose: () => void;
  pollMs: number;
}

export function GiveSheet(props: GiveSheetProps) {
  const { id, here, version, latest, onChanged, onConnected, pollMs } = props;
  const { data, put, setMade } = useMade(props.data, props.onPut);
  const redraw = useNextEnd(data.copies);
  const via = useVia(here, data.hosts);
  const [tab, setTab] = useState<(typeof TABS)[number]["value"]>("copy");
  const [step, setStep] = useState<Step>({ at: "give" });
  // Whoever is in a field stays there while you look at a step or the other tab.
  const [toSend] = useState(() => new PeopleList(readRecipient));
  const [toTell] = useState(() => new PeopleList(readRecipient));
  const { client, sourceId } = useApp();
  const [publisher] = useState(() => new Publisher(client));
  const [syncNew] = useSyncNewCopies(sourceId);
  const [lastUsed, remember] = useShareDest(sourceId);
  const [picked, setPicked] = useState<Partial<PageChoices>>({});
  const { places, connect } = publishPlaces(here, data.hosts);
  const start = places.find((p) => p.address === lastUsed) ?? places[0];
  const choices: PageChoices = {
    hostId: start?.hostId ?? "",
    name: "",
    days: 0,
    sync: newCopySync(syncNew, version, latest),
    ...picked,
  };
  // A page on a server that is not connected any more can't be changed from here.
  const inForce = publicPages(data.copies).active.find((c) => !pagePlace(c, here, data.hosts).disconnected);
  const place = places.find((p) => p.hostId === choices.hostId) ?? places[0];
  // The server that knows the @handles of each field.
  const at = inForce ? pagePlace(inForce, here, data.hosts) : place;
  useDoubtHandles(toSend, via.gone ? undefined : { at: via.hostId, name: via.name });
  useDoubtHandles(toTell, at && { at: at.here ? "" : at.address, name: at.name });
  const give: GiveProps = { id, here, data, version, latest, onPut: put, onChanged };
  const page = step.at === "page" ? data.copies.find((c) => c.id === step.id && c.state !== "removed") : undefined;
  // The page on screen was unpublished, here or elsewhere: its step has nothing to show.
  const on = step.at === "page" && !page ? "pages" : step.at;
  const back = () => {
    if (step.at === "choices") setStep({ at: step.from });
    else if (step.at === "page" && step.changing) setStep({ at: "give" });
    else setStep(on === "page" || on === "new" ? { at: "pages" } : { at: "give" });
  };
  const openPage = (pageId: string) => setStep({ at: "page", id: pageId });
  const shell = {
    visible: true,
    onClose: props.onClose,
    onBack: on === "give" ? undefined : back,
    step: `${on} ${page?.id ?? ""}`,
    screen: on,
    testID: "share-sheet",
    footer: <SaidLine said={props.said} />,
  };
  if (page) return <OnePage key={page.id} sheet={shell} page={page} changing={step.at === "page" && !!step.changing} {...give} />;
  const made = (it: SentCopy) => {
    setMade(it);
    remember(places.find((p) => p.hostId === choices.hostId)?.address ?? "");
    // The name was for that page.
    setPicked(({ name: _, ...rest }) => rest);
    if (step.at === "new") openPage(it.id);
  };
  const publish = { ...give, people: toTell, publisher, choices, places, at, connect, onConnected, pollMs, onMade: made, onEnded: redraw };
  const titles = {
    choices: "Change",
    give: props.title,
    copies: "Copies sent",
    pages: "Public pages",
    new: "New page",
    page: "",
  };
  return (
    <Sheet {...shell} title={titles[on]}>
      {on === "copies" ? <CopiesSent {...give} /> : null}
      {on === "pages" ? <PublicPages {...give} onOpen={openPage} onNew={() => setStep({ at: "new" })} /> : null}
      {on === "new" ? <PublishTab {...publish} onChoose={() => setStep({ at: "choices", from: "new" })} /> : null}
      {on === "choices" ? (
        <NewPageChoices
          choices={choices}
          onChange={setPicked}
          places={places}
          connect={connect}
          onConnected={onConnected}
          onDone={back}
          pollMs={pollMs}
          noSync={!newCopySync(true, version, latest)}
        />
      ) : null}
      {on === "give" ? (
        <>
          <Segmented label="How to give it" options={TABS} value={tab} onChange={setTab} testID="give-tabs" />
          {props.note ? <Note testID="share-note">{props.note}</Note> : null}
          {tab === "copy" ? (
            <SendCopyTab {...give} people={toSend} via={via} onCopies={() => setStep({ at: "copies" })} />
          ) : (
            <PublishTab
              {...publish}
              inForce={inForce}
              onChoose={() => setStep({ at: "choices", from: "give" })}
              onChangePage={(pageId) => setStep({ at: "page", id: pageId, changing: true })}
              onPages={() => setStep({ at: "pages" })}
            />
          )}
          <OwnLink id={id} here={here} query={props.linkQuery} />
        </>
      ) : null}
      {props.error ? (
        <Note tone="error" testID="share-load-error">
          {props.error}
        </Note>
      ) : null}
    </Sheet>
  );
}
