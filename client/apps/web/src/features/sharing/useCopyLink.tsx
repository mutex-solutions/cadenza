/** A link to one frozen copy, separate from sending by name or sharing the original. */
import { useRef, useState } from "react";
import { endsAfter, PAGE_ENDS, type NameLine, type PageDays } from "@cadenza/app-state";
import { newId } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import { Button, ErrorText, Select, SwitchRow, useAction } from "@cadenza/ui-web";
import { copyText } from "../../app/clipboard.ts";
import { useServices } from "../../app/services.tsx";
import { LinkRow } from "./LinkRow.tsx";
import { useLinkCopy } from "./original/useLinkCopy.ts";
import type { Shared } from "./shared.ts";

const ends = PAGE_ENDS.map(({ days, label }) => ({ value: String(days), label }));

export function useCopyLink(what: Shared, host: string, line: NameLine, sending: boolean) {
  const { client } = useServices();
  const begin = useLinkCopy();
  const [days, setDays] = useState<PageDays>(7);
  const [one, setOne] = useState(false);
  const choice = JSON.stringify([host, days, one]);
  // A retry, including after a lost response, must not make a second one-person link.
  const press = useRef<{ choice: string; id: string; end: number }>(undefined);
  const [made, setMade] = useState<{ choice: string; link: string; ok: boolean }>();
  const last = made?.choice === choice ? made : undefined;
  const copy = useAction(async () => {
    const current = begin();
    let link = last?.link;
    if (!link) {
      if (press.current?.choice !== choice) press.current = { choice, id: newId(), end: endsAfter(days) };
      const { id, end } = press.current;
      const result = await line.go(async (as) =>
        client.call("copy-link-create", {
          params: { id: what.id },
          body: {
            host_id: host || (await client.call("share-host-here")).id,
            version: what.version,
            ends_at: end || undefined,
            one_person: one,
            send_id: id,
            ...as,
          },
        }),
      );
      if (!result) return;
      what.reload();
      link = result.out.link;
      if (!link) throw new Error("The server didn't return a link.");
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
        <Select
          label="Copy link expires after"
          options={ends}
          value={String(days)}
          disabled={copy.busy}
          onChange={(v) => setDays(Number(v) as PageDays)}
        />
        <div className="cell-g">
          <SwitchRow
            label={S.shareOriginal.onePerson}
            hint="The link stops when the first person accepts. This doesn't affect Send."
            on={one}
            disabled={copy.busy}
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
