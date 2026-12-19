import { useEffect, useState } from "react";
import { View } from "react-native";
import type { Me } from "@cadenza/app-transport/api";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { errorText, useApp } from "../../context";

/** Settings → Email: a pending address waiting for its verification link. */
export function AccountEmailSection() {
  const { client } = useApp();
  const [me, setMe] = useState<Me | null>(null);
  const [busy, setBusy] = useState(false);
  const [info, setInfo] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    let live = true;
    void client.call("me").then(
      (m) => live && setMe(m),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, [client]);

  async function resend() {
    setBusy(true);
    setError("");
    setInfo("");
    try {
      await client.call("email-verify-resend");
      setInfo("Verification email sent. Check your inbox.");
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  if (!me?.pending_email) return null;
  return (
    <View>
      <SectionLabel>Email</SectionLabel>
      <CellGroup>
        <Cell
          title={me.pending_email}
          sub="Waiting for you to verify it. Check your inbox for the link."
          right={<LinkButton label="Resend" disabled={busy} onPress={() => void resend()} accessibilityLabel="Resend email" />}
        />
      </CellGroup>
      {info ? <Note>{info}</Note> : null}
      {error ? <Note tone="error">{error}</Note> : null}
    </View>
  );
}
