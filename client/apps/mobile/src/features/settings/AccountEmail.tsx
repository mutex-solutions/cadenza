import { useCallback, useEffect, useState } from "react";
import { AppState } from "react-native";
import { needsFreshSignIn } from "@cadenza/app-state";
import type { Me } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { breaksAtDots, SettingRow } from "../../ui/SettingRow";
import { SettingSheet } from "../../ui/SettingSheet";
import { ChangeEmailSheet } from "./ChangeEmailSheet";
import { knowFacts } from "./serverFacts";
import { useSignInAgain } from "./useSignInAgain";
import { useStoppedInvites } from "./useStoppedInvites";

const T = S.accountEmail;

/**
 * The address sign-in codes and shares go to, and changing it. A new address waits until its emailed link is opened; the
 * old one keeps working until then, and the row opens what waits. Without canChange (a Local server sends no email) only
 * that shows.
 */
export function AccountEmail(props: { canChange: boolean }) {
  const { client } = useApp();
  const { toast } = useShell();
  const signInAgain = useSignInAgain();
  const [me, setMe] = useState<Me | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [stale, setStale] = useState(false);
  const [open, setOpen] = useState<"change" | "waits">();
  const stopped = useStoppedInvites(me);

  const load = useCallback(
    () =>
      client.call("me").then(
        (now) => {
          setMe(now);
          knowFacts(client, { email: now.email, emailWaits: !!now.pending_email });
        },
        () => undefined,
      ),
    [client],
  );
  // The emailed link opens in the browser, so look again when the app is back in front.
  useEffect(() => {
    void load();
    const sub = AppState.addEventListener("change", (st) => st === "active" && void load());
    return () => sub.remove();
  }, [load]);

  async function act(run: () => Promise<string>) {
    setBusy(true);
    setError("");
    setStale(false);
    try {
      toast(await run());
      setOpen(undefined);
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
      await load();
      return T.cancelled(me?.email ?? "");
    });

  if (!me || (!props.canChange && !me.pending_email)) return null;
  const title = me.email ? T.change : T.add;
  return (
    <>
      <CellGroup>
        <SettingRow
          title={S.phoneSettings.email}
          value={me.email ? breaksAtDots(me.email) : S.phoneSettings.none}
          chevron
          onPress={() => {
            setError("");
            setOpen(me.pending_email ? "waits" : "change");
          }}
          testID="email"
        />
        {stopped.email ? (
          <Cell
            title={T.invitesStopped}
            right={
              <LinkButton label={T.allowInvites} disabled={stopped.busy} onPress={() => void stopped.allow()} testID="invites-allow" />
            }
            testID="invites-stopped"
          />
        ) : null}
      </CellGroup>
      {stopped.error ? <Note tone="error">{stopped.error}</Note> : null}
      <SettingSheet visible={open === "waits"} title={T.title} onClose={() => setOpen(undefined)} testID="email-waits">
        <CellGroup>
          <Cell
            title={T.waiting(me.pending_email ?? "")}
            sub={T.waitingNote(me.email)}
            right={<LinkButton label="Resend" disabled={busy} onPress={() => void resend()} accessibilityLabel={T.resend} />}
          />
          {me.email && props.canChange ? <SettingRow title={T.cancel} disabled={busy} onPress={() => void keep()} /> : null}
          {props.canChange ? <SettingRow title={title} chevron onPress={() => setOpen("change")} testID="email-change" /> : null}
        </CellGroup>
        {error ? <Note tone="error">{error}</Note> : null}
        {stale ? <Button title={T.signInAgain} onPress={() => void signInAgain()} testID="email-signin" /> : null}
      </SettingSheet>
      <ChangeEmailSheet
        title={title}
        visible={open === "change"}
        onClose={() => setOpen(undefined)}
        onSent={(addr) => {
          setOpen(undefined);
          toast(T.sent(addr));
          void load();
        }}
      />
    </>
  );
}
