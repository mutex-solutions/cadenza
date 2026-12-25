import { useCallback, useEffect, useState } from "react";
import { AppState, View } from "react-native";
import { needsFreshSignIn } from "@cadenza/app-state";
import type { Me } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { errorText, useApp } from "../../context";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { ChangeEmailSheet } from "./ChangeEmailSheet";
import { useSignInAgain } from "./useSignInAgain";

const T = S.accountEmail;

/**
 * Settings → Email: the address sign-in codes and shares go to, and changing it. A new address waits until its emailed
 * link is opened; the old one keeps working until then. Without canChange (a Local server sends no email) only a
 * pending address shows.
 */
export function AccountEmailSection(props: { canChange?: boolean }) {
  const { client } = useApp();
  const signInAgain = useSignInAgain();
  const [me, setMe] = useState<Me | null>(null);
  const [busy, setBusy] = useState(false);
  const [info, setInfo] = useState("");
  const [error, setError] = useState("");
  const [stale, setStale] = useState(false);
  const [changing, setChanging] = useState(false);

  const load = useCallback(() => {
    void client.call("me").then(setMe, () => undefined);
  }, [client]);
  // The emailed link opens in the browser, so look again when the app is back in front.
  useEffect(() => {
    load();
    const sub = AppState.addEventListener("change", (st) => st === "active" && load());
    return () => sub.remove();
  }, [load]);

  async function act(run: () => Promise<string>) {
    setBusy(true);
    setError("");
    setInfo("");
    setStale(false);
    try {
      setInfo(await run());
    } catch (err) {
      setStale(needsFreshSignIn(err));
      setError(needsFreshSignIn(err) ? T.stale : errorText(err));
    } finally {
      setBusy(false);
    }
  }

  const resend = () =>
    act(async () => {
      await client.call("email-verify-resend");
      return T.resent(me?.pending_email ?? "");
    });
  // Setting the current address again drops the pending one.
  const keep = () =>
    act(async () => {
      await client.call("email-address", { body: { email: me?.email ?? "" } });
      load();
      return T.cancelled(me?.email ?? "");
    });

  if (!me || (!props.canChange && !me.pending_email)) return null;
  return (
    <View>
      <SectionLabel>{T.title}</SectionLabel>
      <CellGroup>
        {props.canChange ? (
          <Cell
            title={me.email || T.none}
            sub={T.use}
            right={
              <LinkButton
                label={me.email ? "Change" : "Add"}
                onPress={() => setChanging(true)}
                accessibilityLabel={me.email ? T.change : T.add}
              />
            }
          />
        ) : null}
        {me.pending_email ? (
          <Cell
            title={T.waiting(me.pending_email)}
            sub={T.waitingNote(me.email)}
            right={<LinkButton label="Resend" disabled={busy} onPress={() => void resend()} accessibilityLabel={T.resend} />}
          />
        ) : null}
        {me.pending_email && me.email && props.canChange ? (
          <Cell title={T.cancel} sub={`Keep ${me.email}`} role="button" disabled={busy} onPress={() => void keep()} />
        ) : null}
      </CellGroup>
      {info ? <Note tone="done">{info}</Note> : null}
      {error ? <Note tone="error">{error}</Note> : null}
      {stale ? <Button title={T.signInAgain} onPress={() => void signInAgain()} testID="email-signin" /> : null}
      <ChangeEmailSheet
        title={me.email ? T.change : T.add}
        visible={changing}
        onClose={() => setChanging(false)}
        onSent={(addr) => {
          setChanging(false);
          setError("");
          setStale(false);
          setInfo(T.sent(addr));
          load();
        }}
      />
    </View>
  );
}
