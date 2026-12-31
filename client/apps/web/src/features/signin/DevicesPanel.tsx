import { useCallback, useEffect, useState } from "react";
import { byClientKind, deviceSubtitle, newestOnly } from "@cadenza/app-state";
import type { SigninDevice, SigninDeviceList } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Confirm, ErrorText, Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { ApproveDevice } from "./ApproveDevice.tsx";

/** How many signed-in browsers show before "Show N more". */
const SHOWN = 6;

/**
 * Settings → Devices on a source people sign in to: the phones and browsers signed in to your account, grouped, with
 * sign-out and approving a new one by the code it shows.
 */
export function DevicesPanel({ say }: { say: (message: string) => void }) {
  const { client, onChange } = useServices();
  const [result, setList] = useState<SigninDeviceList | null>(null);
  const list = result?.devices ?? null;
  const [error, setError] = useState<unknown>(null);
  const [all, setAll] = useState(false);
  const [approving, setApproving] = useState(false);
  const [confirm, setConfirm] = useState<SigninDevice | "others">();
  const [ask] = useState(newestOnly);
  const load = useCallback(() => {
    const newest = ask();
    setError(null);
    client.call("signin-devices").then(
      (r) => newest() && setList(r),
      (e: unknown) => {
        if (!newest()) return;
        setList(null);
        setError(e);
      },
    );
  }, [client, ask]);
  useEffect(() => {
    load();
    // An approved device is listed only once it collects its sign-in, a moment after Approve.
    return onChange((e) => {
      if (!e || e.kind === "device.signed_in" || e.kind === "device.changed") load();
    });
  }, [load, onChange]);
  const end = async (d: SigninDevice) => {
    await client.call("signin-device-end", { params: { id: d.id } });
    say(`Signed out ${d.name}`);
    load();
  };
  const endOthers = async () => {
    await client.call("signin-devices-end-others");
    say("Signed out everywhere else");
    load();
  };
  const others = (list ?? []).filter((d) => !d.current).length;
  // A device approved by code can't sign the others out: the server refuses it.
  const byCode = result?.end_others_refused ?? !!(list ?? []).find((d) => d.current)?.approved_by;
  // This browser first, then the most recent.
  const sorted = [...(list ?? [])].sort((a, b) => Number(!!b.current) - Number(!!a.current));
  // The sign-in in use here is always this browser, whatever it was recorded as.
  const groups = byClientKind(sorted.map((d) => (d.current ? { ...d, kind: "browser" } : d)));
  // Phones are never folded: this page is where people check which ones have access.
  const browsers = all ? groups.browser : groups.browser.slice(0, SHOWN);
  const folded = groups.browser.length - browsers.length;
  const row = (d: SigninDevice) => (
    <li key={d.id} className="set-cell">
      <span className="set-tx">
        <span className="set-ink">{d.current ? "This browser" : d.name}</span>
        <small>
          {d.current && `${d.name} · `}
          {deviceSubtitle(d, Date.now(), sorted)}
        </small>
      </span>
      {!d.current && !d.end_refused && (
        <button type="button" className="set-link bad" onClick={() => setConfirm(d)} aria-label={`Sign out ${d.name}`}>
          Sign out
        </button>
      )}
    </li>
  );
  return (
    <div className="set-section">
      {error ? <ErrorText error={error} onRetry={load} /> : null}
      {!error && list === null && <p className="set-hint">Loading…</p>}
      {list !== null && (
        <>
          <h2 className="set-lbl">Phones</h2>
          <ul className="set-cells" aria-label="Phones">
            {groups.phone.map(row)}
            {groups.phone.length === 0 && (
              <li className="set-cell">
                <span className="set-tx">
                  <small>No phone yet.</small>
                </span>
              </li>
            )}
          </ul>
        </>
      )}
      <h2 className="set-lbl">Browsers</h2>
      <ul className="set-cells" aria-label="Browsers">
        {browsers.map(row)}
        {folded > 0 && (
          <li>
            <button type="button" className="set-cell set-more" onClick={() => setAll(true)}>
              Show {folded} more
            </button>
          </li>
        )}
        <li>
          <button type="button" className="set-cell set-add" onClick={() => setApproving(true)}>
            <Icon name="plus" size={18} />
            Approve device
          </button>
        </li>
        {others > 0 && !byCode && (
          <li>
            <button type="button" className="set-cell set-danger" onClick={() => setConfirm("others")}>
              Sign out everywhere else
            </button>
          </li>
        )}
      </ul>
      {list?.some((d) => !d.current && d.end_refused) && <p className="set-note">{S.settings.signsOutOnlyOwn}</p>}
      <p className="set-note">Each one is signed in to your account. A new phone or browser shows a code: approve it here.</p>
      {confirm && (
        <Confirm
          danger
          title={confirm === "others" ? "Sign out everywhere else?" : `Sign out ${confirm.name}?`}
          confirmLabel="Sign out"
          onConfirm={() => (confirm === "others" ? endOthers() : end(confirm))}
          onClose={() => setConfirm(undefined)}
        >
          {confirm === "others" ? "Only this browser will stay signed in." : "It must sign in again to open your library."}
        </Confirm>
      )}
      {approving && (
        <ApproveDevice
          onClose={() => setApproving(false)}
          onDone={(message) => {
            setApproving(false);
            say(message);
            load();
          }}
        />
      )}
    </div>
  );
}
