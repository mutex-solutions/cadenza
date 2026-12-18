import { useState } from "react";
import { linkToken } from "@cadenza/app-state";
import type { Output } from "@cadenza/app-transport";
import { Login } from "./Login.tsx";
import { SetupEmailForm } from "./SetupEmailForm.tsx";

type Legal = Output<"version">["legal"];

/** The path of the emailed setup link; its token is in the fragment. */
const SETUP_LINK_PATH = "/setup/email";

/** Takes the setup link's token from the address once, and clears it from the address bar and history. */
function takeSetupToken(): string | undefined {
  if (location.pathname !== SETUP_LINK_PATH) return undefined;
  const token = linkToken(location.hash);
  history.replaceState(null, "", "/");
  return token;
}

/**
 * First run on a server locked to its owner's address: ask for the address,
 * then, from the emailed link, choose the password and accept the terms.
 */
export function OwnerSetup({ legal, onDone }: { legal?: Legal; onDone: () => void }) {
  const [token] = useState(takeSetupToken);
  if (token) return <Login setup legal={legal} emailToken={token} onDone={onDone} />;
  return <SetupEmailForm legal={legal} />;
}
