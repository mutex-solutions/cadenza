/** A link to one frozen copy, separate from sending by name or sharing the original. */
import { PlainError } from "@cadenza/app-transport";
import { useRef, useState } from "react";
import { endsIn, type NameLine, type PageDays } from "@cadenza/app-state";
import { newId } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { Button, ErrorText, SwitchRow, useAction } from "@cadenza/ui-web";
import { copyText } from "../../app/clipboard.ts";
import { picturesStored } from "../../app/drawnPictures.ts";
import { useServices } from "../../app/services.tsx";
import { LinkRow } from "./LinkRow.tsx";
import { UntilField } from "./original/ShareFields.tsx";
import { useLinkCopy } from "./original/useLinkCopy.ts";
import type { Shared } from "./shared.ts";

export function useCopyLink(what: Shared, host: string, line: NameLine, sending: boolean, hidden: boolean) {
  const { client } = useServices();
  const begin = useLinkCopy();
  const [days, setDays] = useState<PageDays>(7);
  const [one, setOne] = useState(false);
  const choice = JSON.stringify([host, days, one]);
  // A retry, including after a lost response, must not make a second one-person link.
  const press = useRef<{ choice: string; id: string; end: 0 | ReturnType<typeof endsIn> }>(undefined);
  const [made, setMade] = useState<{ choice: string; link: string; ok: boolean }>();
  const last = made?.choice === choice ? made : undefined;
  const copy = useAction(async () => {
    const current = begin();
    let link = last?.link;
    if (!link) {
      if (press.current?.choice !== choice) press.current = { choice, id: newId(), end: days && endsIn(days) };
      const { id, end } = press.current;
      await picturesStored();
      const result = await line.go(async (as) =>
        client.call("copy-link-create", {
          params: { id: what.id },
          body: {
            host_id: host || (await client.call("share-host-here")).id,
            version: what.version,
            ...(end || {}),
            one_person: one,
            send_id: id,
            ...as,
          },
        }),
      );
      if (!result) return;
      what.reload();
      link = result.out.link;
      if (!link) throw new PlainError("The server didn't return a link.");
    }
    if (!current()) return;
    const ok = await copyText(link);
    if (current()) setMade({ choice, link, ok });
  });
  return {
    busy: copy.busy,
    button: (
      <Button busy={copy.busy} disabled={sending} onClick={() => void copy.run()}>
        {last?.ok ? "Copied" : S.shareOriginal.copyLink}
      </Button>
    ),
    fields: (
      <>
        <UntilField days={days} disabled={hidden || copy.busy} showHint={false} onChange={setDays} />
        <div className="cell-g">
          <SwitchRow
            label={S.shareOriginal.onePerson}
            hint={S.shareOriginal.onePersonHint}
            on={one}
            disabled={hidden || copy.busy}
            onToggle={() => setOne(!one)}
          />
        </div>
      </>
    ),
    result: (
      <>
        <ErrorText error={copy.error} />
        {last && !last.ok && <LinkRow link={last.link} />}
      </>
    ),
  };
}
