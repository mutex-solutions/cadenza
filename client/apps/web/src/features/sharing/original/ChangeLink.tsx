/** Changes the end and the name of a link that is out. Only what is different is sent. */
import { useState } from "react";
import { endLine, endsAfter, setShareLink, type PageDays } from "@cadenza/app-state";
import type { ShareLink } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, Dialog, ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { LinkNameField, UntilField } from "./ShareFields.tsx";

export function ChangeLink({ link, onPut, onClose }: { link: ShareLink; onPut: (l: ShareLink) => void; onClose: () => void }) {
  const { client } = useServices();
  // Read once: the list may be read again while this is open.
  const [was] = useState(link);
  const [days, setDays] = useState<PageDays | undefined>(link.ends_at ? undefined : 0);
  const [name, setName] = useState(link.name ?? "");
  const done = useAction(async () => {
    const newEnd = days !== undefined && !(days === 0 && !was.ends_at);
    const newName = name.trim() !== (was.name ?? "");
    if (newEnd || newName)
      onPut(
        await setShareLink(client, was.id, {
          ...(newEnd ? { ends_at: endsAfter(days) } : {}),
          ...(newName ? { name: name.trim() } : {}),
        }),
      );
    onClose();
  });
  return (
    <Dialog className="share-dlg" title={S.shareOriginal.changeTitle} onClose={onClose}>
      <UntilField days={days} endNow={endLine(was.ends_at)} onChange={setDays} />
      <LinkNameField value={name} onChange={setName} />
      <ErrorText error={done.error} />
      <div className="dlg-actions">
        <Button variant="pri" busy={done.busy} onClick={() => void done.run()}>
          {S.shareOriginal.done}
        </Button>
      </div>
    </Dialog>
  );
}
