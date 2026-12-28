// The line under a note's title that always says who can read it, the dialog behind it, and what is said once about
// agents reading along.
import { useCallback, useEffect, useState } from "react";
import { accessLine, copyWaitLine, newestOnly, newNoteLine, noteWords, pageState, watchCount } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Icon, useAction } from "@cadenza/ui-web";
import { AccessSign } from "../../../app/AccessSign.tsx";
import { useServices } from "../../../app/services.tsx";
import { ShareDialog } from "../../sharing/index.ts";
import Mentions from "../mentions/Mentions.tsx";
import { artifactPath } from "../paths.ts";
import { useArtifactAccess } from "../useArtifactAccess.ts";
import { WhoCanReadDialog } from "../WhoCanReadDialog.tsx";
import { everythingSeenPref, notesStartPref } from "../../../app/notePrefs.ts";
import type { NoteSession } from "./noteSession.ts";

interface Props {
  title: string;
  /** None before the note's first version. */
  artifactId?: string;
  version: number;
  session?: NoteSession;
  /** Deletes a note that has no version yet. */
  onDelete?: () => void;
}

export function NoteAccess(props: Props) {
  /** Pressed before the note had a version: the dialog opens once it has one. */
  const [asked, setAsked] = useState(false);
  return props.artifactId ? (
    <Kept {...props} artifactId={props.artifactId} asked={asked} />
  ) : (
    <New {...props} onAsk={() => setAsked(true)} />
  );
}

/** A note nobody else has yet. */
function New({ session, onDelete, onAsk }: Props & { onAsk: () => void }) {
  const { client, toaster } = useServices();
  const start = notesStartPref.use();
  const seen = everythingSeenPref.use();
  const [level, setLevel] = useState<number>();
  useEffect(() => {
    let live = true;
    client.call("access").then(
      (a) => live && setLevel(a.level),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);
  const onlyYou = () => {
    notesStartPref.set("owner");
    everythingSeenPref.set(true);
    if (session && !session.hold.startOnlyYou(true))
      toaster.show("This note already follows your access level. New ones start as Only you.");
  };
  const line = newNoteLine(session?.hold.startsOnlyYou ?? start === "owner", level);
  // Access belongs to an artifact, and the note is one from its first version on.
  const change = useAction(async () => {
    if (!session) return;
    await session.leave();
    if (session.hold.artifactId) return onAsk();
    toaster.show("Write something first, then choose who can read it.");
  });
  return (
    <>
      <p className="cz-note-access">
        <button type="button" className="cz-note-access" aria-haspopup="dialog" disabled={change.busy} onClick={() => void change.run()}>
          <AccessSign words={line} size={16} />
          <span>{line}</span>
          <Icon name="chev" size={16} />
        </button>
        {onDelete && (
          <button type="button" className="cz-link" onClick={onDelete}>
            Delete
          </button>
        )}
      </p>
      {(level ?? 0) >= 4 && !seen && start === "level" && (
        <p className="cz-note-strip" role="status">
          {noteWords.everything}{" "}
          <button type="button" className="cz-link" onClick={onlyYou}>
            {noteWords.makeOnlyYou}
          </button>
          <button type="button" className="cz-link" onClick={() => everythingSeenPref.set(true)}>
            OK
          </button>
        </p>
      )}
    </>
  );
}

/** A page that is switched off or ended is not published now. */
const OPEN = new Set(["active", "unconfirmed"]);

/** A note with a version: its access, and its public page when it has one. */
function Kept({ artifactId, version, title, asked }: Props & { artifactId: string; asked: boolean }) {
  const { client, onChange, source } = useServices();
  const access = useArtifactAccess(artifactId);
  const [copies, setCopies] = useState<SentCopy[]>([]);
  const [open, setOpen] = useState(asked);
  const [showPeople, setShowPeople] = useState(false);
  const [{ people, invited }, setPeople] = useState({ people: 1, invited: 0 });
  useEffect(
    () => watchCount({ client, id: artifactId, onChange }, (people, invited) => setPeople({ people, invited })),
    [client, artifactId, onChange],
  );
  const [ask] = useState(newestOnly);
  const load = useCallback(() => {
    const newest = ask();
    client.call("artifact-copies", { params: { id: artifactId } }).then(
      (out) => {
        if (newest()) setCopies(out.copies.filter((c) => c.audience === "public" && c.state !== "removed" && OPEN.has(pageState(c))));
      },
      () => undefined,
    );
  }, [client, artifactId, ask]);
  // A copy's wait moves with every save.
  useEffect(() => {
    load();
    // No event: the app was away and caught up.
    return onChange((e) => {
      if (!e || e.kind.startsWith("copy.") || (e.kind === "draft.changed" && e.thread === artifactId)) load();
    });
  }, [load, onChange, artifactId, version]);
  const update = useAction(async (id: string) => {
    await client.call("copy-update", { params: { id } });
    load();
  });
  const link = copies.find((c) => c.sync === "auto") ?? copies[0];
  const readers = access.access && accessLine(access.access, { publicLink: !!link });
  const wait = link?.sync === "auto" ? copyWaitLine(link) : undefined;
  return (
    <>
      <button type="button" className="cz-note-access" disabled={!access.access} onClick={() => setOpen(true)}>
        {link ? <Icon name="globe" size={16} /> : readers && <AccessSign words={readers} size={16} />}
        <span>{people > 1 && readers === S.libraryLater.onlyYou ? S.member.readBy(readers, true) + readers : (readers ?? "…")}</span>
        <Icon name="chev" size={16} />
      </button>
      {(people > 1 || invited > 0) && (
        <button type="button" className="cz-note-access" onClick={() => setShowPeople(true)}>
          <Icon name="people" size={16} />
          <span>{S.member.others(people, invited)}</span>
          <Icon name="chev" size={16} />
        </button>
      )}
      <Mentions key={artifactId} id={artifactId} names={access.names} hasRoster refresh={load} />
      {showPeople && (
        <ShareDialog
          id={artifactId}
          title={title}
          kind="canvas"
          showPeople
          link={(source?.url ?? location.origin) + artifactPath(artifactId)}
          onClose={() => setShowPeople(false)}
        />
      )}
      {wait && link && (
        <p className="cz-hint cz-note-link">
          {wait.text}
          {wait.updateNow && (
            <>
              {" · "}
              <button type="button" className="cz-link" disabled={update.busy} onClick={() => void update.run(link.id)}>
                Update now
              </button>
            </>
          )}
        </p>
      )}
      {open && access.access && (
        <WhoCanReadDialog
          artifact={{ kind: "canvas" }}
          access={access.access}
          level={access.level}
          names={access.names}
          onClose={() => setOpen(false)}
          onChanged={() => void access.reload()}
        />
      )}
    </>
  );
}
