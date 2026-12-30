/**
 * Share: open the artifact itself to others, or give away a copy of the version on screen. Send a copy goes to people,
 * Publish makes a page anybody can open.
 * What is one tap further (the choices, the copies sent, the public pages, one page) is a step in this same sheet.
 */
import { useLayoutEffect, useState } from "react";
import {
  copiesTitle,
  LinkMaker,
  newCopySync,
  nobodyToSend,
  PageConnections,
  pagePlace,
  pageState,
  placeKey,
  PeopleList,
  publicPages,
  Publisher,
  publishPlaces,
  readRecipient,
  SHARE_START,
  type PageChoices,
  type PublishPlace,
  type ShareChoices,
} from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { useApp } from "../../context";
import { useShareDest } from "../../native/shareDest";
import { useSyncNewCopies } from "../../native/syncNewCopies";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { Segmented } from "../../ui/Segmented";
import { Sheet } from "../../ui/Sheet";
import { Alone } from "./Alone";
import { CopiesSent } from "./CopiesSent";
import { useFirstShare } from "./FirstShareCard";
import type { GiveProps } from "./give";
import { useChosenSource } from "../sources/useChosenSource";
import { NewPageChoices } from "./NewPageChoices";
import { OnePage } from "./OnePage";
import { OriginalSteps } from "./OriginalSteps";
import { standing, stepTitle, type OriginalStep } from "./originalTrail";
import { OwnLink } from "./OwnLink";
import { PublicPages } from "./PublicPages";
import { PublishTab } from "./PublishTab";
import { SaidLine } from "./SaidLine";
import { SendCopyTab } from "./SendCopyTab";
import { ShareTab, type Went } from "./ShareTab";
import { useAct } from "./useAct";
import { useDoubtHandles } from "./useDoubtHandles";
import { useMade } from "./useMade";
import { useNextEnd } from "./useNextEnd";
import { useSharing } from "./useSharing";
import { useSteadyBody } from "./useSteadyBody";
import { useVia } from "./useVia";

const TABS = [
  { value: "share", label: S.shareOriginal.tab },
  { value: "copy", label: "Send a copy" },
  { value: "publish", label: "Publish" },
] as const;
type Tab = (typeof TABS)[number]["value"];

type Step =
  | { at: "give" }
  | { at: "copies" }
  | { at: "pages" }
  /** made: the page this step has published, while it stays for those who were not told. */
  | { at: "new"; made?: string }
  | { at: "choices"; from: "give" | "new" }
  | { at: "page"; id: string; changing?: boolean };

interface GiveSheetProps extends GiveProps {
  clearSaid: () => void;
  startAtPeople?: boolean;
  title: string;
  note?: string;
  linkQuery?: string;
  error: string;
  /** What the last press did. */
  said: string;
  onConnected: () => void;
  onAgents?: () => void;
  onClose: () => void;
  pollMs: number;
}

export function GiveSheet(props: GiveSheetProps) {
  const { id, here, version, latest, onChanged, onConnected, pollMs } = props;
  const { data, put, setMade } = useMade(props.data, props.onPut);
  const app = useApp();
  const of = useSharing(app, id, !!data.share);
  const { sharing } = of;
  const redraw = useNextEnd([...data.copies, ...(sharing?.links ?? [])]);
  const via = useVia(here, data.hosts);
  const [tab, setTab] = useState<Tab>(data.share && here.mode !== "local" ? "share" : "copy");
  const [step, setStep] = useState<Step>({ at: "give" });
  // The steps behind the tab Share, the last one on screen. Public pages and copies opened from there lead back to it.
  const [trail, setTrail] = useState<OriginalStep[]>(props.startAtPeople ? [{ at: "who" }] : []);
  const steps = sharing ? standing(trail, sharing) : [];
  const original = step.at === "give" ? steps.at(-1) : undefined;
  // Whoever is in a field stays there while you look at a step or the other tab.
  const [toShare] = useState(() => new PeopleList(readRecipient));
  const [toSend] = useState(() => new PeopleList(readRecipient));
  const [toTell] = useState(() => new PeopleList(readRecipient));
  // Another page is for other people, each time.
  const [toTellNew, setToTellNew] = useState(() => new PeopleList(readRecipient));
  const [touching, setTouching] = useState(false);
  const steady = useSteadyBody();
  const { client, sourceId } = app;
  const { nav } = useShell();
  const [publisher] = useState(() => new Publisher(client));
  const [maker] = useState(() => new LinkMaker(client));
  const [shareChoices, setShareChoices] = useState<ShareChoices>(SHARE_START);
  // What went out with these choices, and a link on its way: both outlive a look at another tab or step.
  const [went, setWent] = useState<Went>({});
  // Can edit stops Keep up to date, so the pages and copies are read again too.
  const changed = () => {
    of.reload();
    onChanged();
  };
  const copying = useAct(changed, changed);
  const look = () => {
    props.onClose();
    nav({ type: "open", source: sourceId, id });
  };
  const closed = sharing?.taken_down ? S.shareOriginal.takenDown : here.mode === "local" ? S.shareOriginal.local(here.name) : "";
  const before = useFirstShare(id, tab === "share" && !closed ? sharing : undefined);
  const [syncNew] = useSyncNewCopies(sourceId);
  const [lastUsed, remember] = useShareDest(sourceId);
  const [picked, setPicked] = useState<Partial<PageChoices>>({});
  const { connections, places, connect, place, choosePlace } = usePagePlace(here, data.hosts, lastUsed);
  const choices: PageChoices = {
    name: "",
    days: 0,
    sync: newCopySync(syncNew, version, latest),
    ...picked,
    hostId: place?.hostId ?? "",
  };
  // A page on a server that is not connected any more can't be changed from here.
  const inForce = publicPages(data.copies).active.find((c) => !pagePlace(c, here, data.hosts).disconnected);
  // The server that knows the @handles of each field.
  const at = inForce ? { ...pagePlace(inForce, here, data.hosts), hostId: inForce.host_id ?? "" } : place;
  useDoubtHandles(toSend, via.gone ? undefined : { at: via.hostId, name: via.name }, via.chosen);
  // By its id: another server can come back under the same address.
  useDoubtHandles(toTell, at && { at: at.here ? "" : at.hostId, name: at.name }, choices.hostId);
  useDoubtHandles(toTellNew, place && { at: place.here ? "" : place.hostId, name: place.name }, choices.hostId);
  const give: GiveProps = { id, here, data, version, latest, onPut: put, onChanged };
  const page = step.at === "page" ? data.copies.find((c) => c.id === step.id && c.state !== "removed") : undefined;
  // The page on screen was unpublished, here or elsewhere: its step has nothing to show.
  const on = step.at === "page" && !page ? "pages" : step.at;
  const back = () => {
    if (original) setTrail(steps.slice(0, -1));
    else if (step.at === "choices") setStep({ at: step.from });
    else if (step.at === "page" && step.changing) setStep({ at: "give" });
    else setStep(on === "page" || on === "new" ? { at: "pages" } : { at: "give" });
  };
  const openNew = () => {
    setToTellNew(new PeopleList(readRecipient));
    setStep({ at: "new" });
  };
  const openPage = (pageId: string) => setStep({ at: "page", id: pageId });
  const shell = {
    visible: true,
    onClose: props.onClose,
    onBack: on === "give" && !original ? undefined : back,
    step: original ? JSON.stringify(original) : `${on} ${page?.id ?? ""}`,
    screen: original?.at ?? on,
    testID: "share-sheet",
    onTouching: setTouching,
    minBody: on === "give" && !original && data.share && !closed ? steady : undefined,
    footer: <SaidLine said={props.said} />,
  };
  if (page) return <OnePage key={page.id} sheet={shell} page={page} changing={step.at === "page" && !!step.changing} {...give} />;
  const onPlace = (p: PublishPlace) => choosePlace(placeKey(p));
  const made = (it: SentCopy) => {
    setMade(it);
    remember(place?.address ?? "");
    // The name was for that page.
    setPicked(({ name: _, ...rest }) => rest);
    setStep((s) => (s.at === "new" ? { ...s, made: it.id } : s));
  };
  const publish = {
    touching,
    ...give,
    connections,
    publisher,
    choices,
    places,
    place,
    onPlace,
    connect,
    onConnected,
    pollMs,
    onMade: made,
    onEnded: redraw,
  };
  const titles = {
    choices: "Change",
    give: props.title,
    copies: copiesTitle(data.copies),
    pages: "Public pages",
    new: "New page",
    page: "",
  };
  return (
    <Sheet {...shell} title={original && sharing ? stepTitle(original, sharing) : titles[on]}>
      {on === "copies" ? <CopiesSent {...give} /> : null}
      {on === "pages" ? <PublicPages {...give} onOpen={openPage} onNew={openNew} /> : null}
      {on === "new" ? (
        <PublishTab
          {...publish}
          people={toTellNew}
          at={place}
          inForce={data.copies.find((c) => step.at === "new" && c.id === step.made && pageState(c) === "active")}
          onChoose={() => setStep({ at: "choices", from: "new" })}
          onChangePage={openPage}
          onFinished={(it) => setStep((s) => (s.at === "new" ? { at: "page", id: it.id } : s))}
        />
      ) : null}
      {on === "choices" ? (
        <NewPageChoices
          choices={choices}
          onChange={setPicked}
          places={places}
          place={place}
          onPlace={onPlace}
          onDone={back}
          noSync={!newCopySync(true, version, latest)}
        />
      ) : null}
      {original && sharing ? (
        <OriginalSteps
          closed={closed}
          before={before}
          onLook={look}
          id={id}
          step={original}
          sharing={sharing}
          maker={maker}
          choices={shareChoices}
          copies={data.copies}
          onChoose={(chosen) => {
            setShareChoices(chosen);
            setWent({});
            copying.forget();
          }}
          onPut={of.put}
          onPerson={of.putPerson}
          onChanged={changed}
          onStep={(next) => setTrail([...steps, next])}
          onBack={(n = 1) => setTrail(steps.slice(0, -n))}
          onMade={(link) => {
            of.put(link);
            setTrail([...steps.slice(0, -1), { at: "link", id: link.id }]);
          }}
          onPages={() => setStep({ at: "pages" })}
          onCopies={() => setStep({ at: "copies" })}
          onAgents={props.onAgents}
        />
      ) : null}
      {on === "give" && !original ? (
        <>
          <Segmented
            label="Sharing options"
            options={data.share ? TABS : TABS.slice(1)}
            value={tab}
            onChange={(next) => {
              props.clearSaid();
              setTab(next);
            }}
            testID="give-tabs"
          />
          {props.note && tab !== "share" ? <Note testID="share-note">{props.note}</Note> : null}
          {tab === "share" && !sharing?.taken_down && nobodyToSend(here, data.hosts) ? (
            <Alone here={here} hosts={data.hosts} onConnected={onConnected} pollMs={pollMs} />
          ) : tab === "share" ? (
            <ShareTab
              closed={closed}
              {...give}
              of={of}
              people={toShare}
              maker={maker}
              choices={shareChoices}
              before={before}
              copying={copying}
              went={went}
              onWent={(given) => setWent((w) => ({ ...w, given }))}
              onChanged={changed}
              onLinked={(link) => {
                of.put(link);
                setWent({ given: { to: "" }, link: link.id });
                // The name was for that link.
                setShareChoices((c) => ({ ...c, name: "" }));
              }}
              onStep={(next) => setTrail([next])}
              onLook={look}
            />
          ) : tab === "copy" ? (
            <SendCopyTab
              touching={touching}
              {...give}
              people={toSend}
              via={via}
              onCopies={() => setStep({ at: "copies" })}
              onConnected={onConnected}
              pollMs={pollMs}
            />
          ) : (
            <PublishTab
              {...publish}
              people={toTell}
              at={at}
              inForce={inForce}
              onChoose={() => setStep({ at: "choices", from: "give" })}
              onChangePage={(pageId) => setStep({ at: "page", id: pageId, changing: true })}
              onPages={() => setStep({ at: "pages" })}
            />
          )}
          {tab === "share" && sharing ? <OwnLink id={id} here={here} query={props.linkQuery} /> : null}
        </>
      ) : null}
      {props.error || of.error ? (
        <>
          <Note tone="error" testID="share-load-error">
            {props.error || of.error}
          </Note>
          <LinkButton inset label="Try again" onPress={props.error ? onChanged : of.reload} />
        </>
      ) : null}
    </Sheet>
  );
}

/** Keep the page destination and its connection while another tab is open. */
function usePagePlace(here: GiveProps["here"], hosts: GiveProps["data"]["hosts"], lastUsed: string) {
  const [connections] = useState(() => new PageConnections());
  useLayoutEffect(() => connections.update(hosts), [connections, hosts]);
  const { places, connect } = publishPlaces(here, hosts);
  const start = places.find((p) => p.address === lastUsed) ?? places[0];
  // It begins anew only when the phone has read the place used last.
  const { to: placeId, choose: choosePlace } = useChosenSource(
    places.map((p) => ({ id: placeKey(p) })),
    lastUsed,
    start && placeKey(start),
  );
  /** Where a new page goes. None once that server is gone: the person chooses another. */
  const place = places.find((p) => placeKey(p) === placeId);
  return { connections, places, connect, place, choosePlace };
}
