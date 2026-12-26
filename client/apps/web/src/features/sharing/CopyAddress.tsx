/** Copy in a row that doesn't show the address. When the browser can't copy, the address appears, selected. */
import { useState } from "react";
import { Button } from "@cadenza/ui-web";
import { copyText } from "../../app/clipboard.ts";
import { ByHand } from "./ByHand.tsx";

export function CopyAddress({ link, label }: { link: string; label: string }) {
  const [copied, setCopied] = useState<boolean | null>(null);
  return (
    <>
      <Button variant="link" aria-label={copied ? `Copied: ${label}` : label} onClick={() => void copyText(link).then(setCopied)}>
        {copied ? "Copied" : "Copy"}
      </Button>
      {copied === false && <ByHand link={link} />}
    </>
  );
}
