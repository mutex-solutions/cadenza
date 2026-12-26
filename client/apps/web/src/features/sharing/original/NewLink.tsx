/** New link: its choices, and the button that makes it and copies its address. */
import { useState } from "react";
import { LinkMaker, NameLine, SHARE_START } from "@cadenza/app-state";
import type { ArtifactSharing, ShareLink } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { useLinkCopy } from "./useLinkCopy.ts";
import { copyText } from "../../../app/clipboard.ts";
import { useServices } from "../../../app/services.tsx";
import { SeenAs } from "../../names/SeenAs.tsx";
import type { Shared } from "../shared.ts";
import { FirstShareNote, useFirstShare } from "./FirstShareNote.tsx";
import { ShareFields } from "./ShareFields.tsx";

export function NewLink({
  what: { id, kind },
  data,
  onLook,
  onPut,
  onMade,
}: {
  what: Pick<Shared, "id" | "kind">;
  data: ArtifactSharing;
  /** Closes Share, so the artifact can be looked through. */
  onLook: () => void;
  onPut: (link: ShareLink) => void;
  onMade: (link: ShareLink) => void;
}) {
  const beginCopy = useLinkCopy();
  const { client, toaster } = useServices();
  const [choices, setChoices] = useState(SHARE_START);
  const [maker] = useState(() => new LinkMaker(client));
  const [line] = useState(() => new NameLine(client));
  const { first, isFirst } = useFirstShare(id, data);
  const make = useAction(async () => {
    const current = beginCopy();
    const got = await line.go(({ as }) => maker.make(id, choices, as));
    if (!got) return;
    onPut(got.out);
    if (!current()) return;
    // When the browser can't copy, the page of the link shows its address.
    const copied = await copyText(got.out.address ?? "");
    if (!current()) return;
    if (copied) toaster.show("Link copied");
    onMade(got.out);
  });
  return (
    <>
      {isFirst && <FirstShareNote first={first} kind={kind} onLook={onLook} />}
      <ShareFields value={choices} onChange={setChoices} />
      <SeenAs line={line} kind="send" />
      <ErrorText error={make.error} />
      <div className="dlg-actions">
        <Button variant="pri" busy={make.busy} disabled={isFirst && !first} onClick={() => void make.run()}>
          {S.shareOriginal.makeLink}
        </Button>
      </div>
    </>
  );
}
