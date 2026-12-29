import { useEffect, useState } from "react";
import type { Me } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";

/**
 * Your email while it takes no invites, "" otherwise, and the way back. Asked again whenever me is; a server that doesn't
 * know the question has none.
 */
export function useStoppedInvites(me: Me | null) {
  const { client } = useApp();
  const { toast } = useShell();
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!me?.email) return;
    let current = true;
    client.call("invites-stopped").then(
      (r) => current && setEmail(r.email ?? ""),
      () => undefined,
    );
    return () => {
      current = false;
    };
  }, [client, me]);

  async function allow() {
    setBusy(true);
    setError("");
    try {
      await client.call("invites-allow", { body: { email } });
      setEmail("");
      toast(S.accountEmail.invitesAllowed(email));
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  return { email: email === me?.email ? email : "", busy, error, allow };
}
