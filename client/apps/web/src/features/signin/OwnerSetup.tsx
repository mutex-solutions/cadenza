import { useState } from "react";
import { linkToken } from "@cadenza/app-state";
import type { Output } from "@cadenza/app-transport";
import { FinishSetup } from "./FinishSetup.tsx";
import { SetupEmailForm } from "./SetupEmailForm.tsx";

type Legal = Output<"version">["legal"];

/** The path of the emailed setup link; its token and address are in the fragment. */
const SETUP_LINK_PATH = "/setup/email";

/** Takes the setup link's token and address from the address bar once, and clears them from it and from history. */
function takeSetupLink(): { token: string; email?: string } | undefined {
  if (location.pathname !== SETUP_LINK_PATH) return undefined;
  const token = linkToken(location.hash);
  const email = new URLSearchParams(location.hash.replace(/^#/, "")).get("email") || undefined;
  history.replaceState(null, "", "/");
  return token ? { token, email } : undefined;
}

/**
 * First run on a server locked to its owner's address: ask for the address
 * and the emailed code, or, from the emailed link, finish setting up; there
 * is no password.
 */
export function OwnerSetup({ legal, onDone }: { legal?: Legal; onDone: () => void }) {
  const [link] = useState(takeSetupLink);
  if (link) return <FinishSetup emailToken={link.token} email={link.email} legal={legal} onDone={onDone} />;
  return <SetupEmailForm legal={legal} onDone={onDone} />;
}
