/** Share → Share: opens the artifact itself to people, by @name or email or with a link. */
import { useState, type ReactNode } from "react";
import {
  firstShareWords,
  giveOriginal,
  linkAddress,
  LinkMaker,
  oneGiven,
  onePersonRoom,
  outCount,
  accountFirstLine,
  limitLine,
  SHARE_START,
  shareChoicesLine,
  shareLinkState,
  type OneGiven,
  type ShareCopies,
  type ShareSource,
} from "@cadenza/app-state";
import type { ArtifactSharing } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, useAction } from "@cadenza/ui-web";
import { useLinkCopy } from "./useLinkCopy.ts";
import { copyText } from "../../../app/clipboard.ts";
import { useServices } from "../../../app/services.tsx";
import { ByHand } from "../ByHand.tsx";
import { Cell } from "../Cell.tsx";
import { PeopleForm } from "../PeopleForm.tsx";
import type { Shared } from "../shared.ts";
import { useSending } from "../useSending.ts";
import { ActionError } from "./ActionError.tsx";
import { ChangeChoices } from "./ChangeChoices.tsx";
import { FirstShareNote, useFirstShare } from "./FirstShareNote.tsx";
import type { Sharing } from "./useSharing.ts";

const W = S.shareOriginal;

/** One press can outlive a visit to another tab or to Who can see it. */
export function useShareDraft({ id, reload }: Shared, here: ShareSource, sharing: Sharing) {
  const { client } = useServices();
  const [choices, setChoices] = useState(SHARE_START);
  const [links] = useState(() => new LinkMaker(client));
  const [copied, setCopied] = useState<{ id: string; address?: string; ok?: boolean }>();
  const [went, setWent] = useState<OneGiven>();
  const copying = useAction((run: () => Promise<void>) => run());
  const sending = useSending(
    async (people, line) => {
      const done = await giveOriginal(client, people, { id, choices, line });
      if (done) setWent((before) => oneGiven(done) ?? before);
      return done;
    },
    () => {
      sharing.reload();
      reload();
    },
    { at: "", name: here.name, host: "" },
    choices.onePerson,
  );
  return { sending, choices, setChoices, links, copied, setCopied, went, setWent, copying };
}

export function SharePane({
  draft,
  what,
  given,
  data,
  sharing,
  notice,
  onWho,
  onLook,
}: {
  draft: ReturnType<typeof useShareDraft>;
  what: Shared;
  /** The copies and pages that are out, and what may still be sent. */
  given: Pick<ShareCopies, "copies" | "left" | "accountFirst" | "admin">;
  data: ArtifactSharing;
  sharing: Sharing;
  /** What went wrong with reading who can see it. */
  notice: ReactNode;
  onWho: () => void;
  /** Closes Share, so the artifact can be looked through. */
  onLook: () => void;
}) {
  const beginCopy = useLinkCopy();
  const { client } = useServices();
  const { id } = what;
  const [changing, setChanging] = useState(false);
  const { first, isFirst } = useFirstShare(id, data);
  const { sending, choices, setChoices, links, copied, setCopied, went, setWent, copying: copy } = draft;
  const { line } = sending;
  // The one copied last, while it lets people in: a second press must not make another for one person.
  const last = copied && data.links.find((l) => l.id === copied.id);
  const again = !!last && shareLinkState(last) === "active";
  const copyLink = async () => {
    const current = beginCopy();
    const finish = async (id: string, address = "") => {
      if (!current()) return;
      const ok = await copyText(address);
      if (current()) setCopied({ id, address, ok });
    };
    if (last && again) {
      // It may have moved since.
      const { address = "" } = await linkAddress(client, last.id);
      return finish(last.id, address);
    }
    const got = await line
      .go(({ as }) => links.copy(id, choices, data.links, as))
      .finally(() => links.unsure && setWent({ to: "", lost: true }));
    if (!got) return;
    setWent({ to: "" });
    const { link } = got.out;
    sharing.put(link);
    // Even if we left before copying, the next press must reuse this one-person link.
    setCopied({ id: link.id });
    await finish(link.id, link.address);
  };
  const one = choices.onePerson ? onePersonRoom(sending.people, went) : undefined;
  const looking = isFirst && !first;
  const { line: role, more } = shareChoicesLine(choices);
  const count = outCount(data, given.copies);
  const who = count && (
    <div className="cell-g">
      <Cell line={W.who} more={count} onOpen={onWho} />
    </div>
  );
  if (data.taken_down)
    return (
      <>
        <p className="dlg-hint">{W.takenDown}</p>
        {notice}
        {who}
      </>
    );
  const { all } = firstShareWords(undefined);
  return (
    <>
      {isFirst ? <FirstShareNote first={first} onLook={onLook} /> : <p className="dlg-hint">{all}</p>}
      <PeopleForm
        sending={sending}
        here=""
        lately
        limit={one?.line || limitLine(sending.people, "", given.left)}
        hint={one?.line ? "" : accountFirstLine(sending.people, "", given)}
        wrong={one?.send === false && !sending.nobody}
        disabled={looking || copy.busy || one?.send === false}
        beside={
          <Button
            busy={copy.busy}
            disabled={looking || sending.busy || one?.copy === false || (!!one && !!copied && !again)}
            onClick={() => void copy.run(copyLink)}
          >
            {copied?.ok ? "Copied" : W.copyLink}
          </Button>
        }
      >
        <div className="cell-g">
          <Cell line={role} more={more}>
            <Button
              variant="link"
              aria-label="Change what they can do and more"
              // What is on its way goes out as it was chosen.
              disabled={sending.busy || copy.busy}
              onClick={() => setChanging(true)}
            >
              {W.changeTitle}
            </Button>
          </Cell>
        </div>
      </PeopleForm>
      <span className="sr-only" role="status">
        {copied?.ok ? "The link is copied." : ""}
      </span>
      {again && copied?.address && !copied.ok && <ByHand link={copied.address} />}
      <ActionError error={copy.error} />
      {notice}
      {!(one && went?.to && !went.lost) && <p className="note">{W.accept}</p>}
      {who}
      {changing && (
        <ChangeChoices
          choices={choices}
          onDone={(c) => {
            copy.setError(null);
            setChoices(c);
            setCopied(undefined);
            setWent(undefined);
          }}
          onClose={() => setChanging(false)}
        />
      )}
    </>
  );
}
