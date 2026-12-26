/** Copy in the row of a link: its address is asked for at the press, since the list never holds it. */
import { useState } from "react";
import { linkAddress } from "@cadenza/app-state";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { copyText } from "../../../app/clipboard.ts";
import { useServices } from "../../../app/services.tsx";
import { ByHand } from "../ByHand.tsx";

export function CopyLink({ id, label }: { id: string; label: string }) {
  const { client } = useServices();
  const [copied, setCopied] = useState<{ address: string; ok: boolean }>();
  const copy = useAction(async () => {
    const { address = "" } = await linkAddress(client, id);
    setCopied({ address, ok: await copyText(address) });
  });
  return (
    <>
      <Button variant="link" aria-label={copied?.ok ? `Copied: ${label}` : label} busy={copy.busy} onClick={() => void copy.run()}>
        {copied?.ok ? "Copied" : "Copy"}
      </Button>
      {copied && !copied.ok && <ByHand link={copied.address} />}
      <ErrorText error={copy.error} />
    </>
  );
}
