import { useLayoutEffect, useState } from "react";
import { linkToken } from "@cadenza/app-state";
import type { Output } from "@cadenza/app-transport";
import { FinishSetup } from "./FinishSetup.tsx";
import { SetupEmailForm } from "./SetupEmailForm.tsx";

type Legal = Output<"version">["legal"];

/** The path of the emailed setup link; its token and address are in the fragment. */
const SETUP_LINK_PATH = "/setup/email";

/** The setup link's token and address, from the address bar. */
function setupLink(): { token: string; email?: string } | undefined {
  if (location.pathname !== SETUP_LINK_PATH) return undefined;
  const token = linkToken(location.hash);
  const email = new URLSearchParams(location.hash.replace(/^#/, "")).get("email") || undefined;
  return token ? { token, email } : undefined;
}

/** First run on a server locked to its owner's address: the emailed code or link sets it up, with no password. */
export function OwnerSetup({ legal, onDone }: { legal?: Legal; onDone: () => void }) {
  const [link] = useState(setupLink);
  // Cleared from the address and from history once this shows: React may draw it, throw that away and draw it anew.
  useLayoutEffect(() => {
    if (location.pathname === SETUP_LINK_PATH) history.replaceState(null, "", "/");
  }, []);
  if (link) return <FinishSetup emailToken={link.token} email={link.email} legal={legal} onDone={onDone} />;
  return <SetupEmailForm legal={legal} onDone={onDone} />;
}
