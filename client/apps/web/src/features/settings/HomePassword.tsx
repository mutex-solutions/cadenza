import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { homePasswordControl } from "@cadenza/app-state";
import type { SigninSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, ErrorText, SwitchRow, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useLatest } from "../../app/useLatest.ts";

/** Local owners only. Older servers omit the switch, so never send them the password. */
export function HomePassword({ children }: { children: ReactNode }) {
  const { client } = useServices();
  const [settings, setSettings] = useState<SigninSettings>();
  const [loadError, setLoadError] = useState<unknown>();
  const [editing, setEditing] = useState(false);
  const [password, setPassword] = useState("");
  const group = useRef<HTMLDivElement>(null);
  const actions = useRef<HTMLDivElement>(null);
  const begin = useLatest();
  const load = useCallback(() => {
    const latest = begin();
    void client.call("signin-settings").then(
      (s) => {
        if (!latest()) return;
        setSettings(s);
        setLoadError(null);
      },
      (error: unknown) => latest() && setLoadError(error),
    );
  }, [client, begin]);
  useEffect(() => {
    // Keep the direction of an open confirmation fixed. Read again when it closes.
    if (editing) return;
    load();
    window.addEventListener("focus", load);
    return () => {
      begin();
      window.removeEventListener("focus", load);
    };
  }, [begin, load, editing]);
  useLayoutEffect(() => {
    const card = group.current;
    if (!card) return;
    const form = card.querySelector("form");
    const target = card.querySelector<HTMLElement>(editing ? "input" : "[role=switch]:not(:disabled)") ?? card;
    target.focus({ preventScroll: true });
    // Show the warning or switch label too, giving the control priority on a short screen.
    (form ?? card).scrollIntoView?.({ block: "nearest" });
    target.scrollIntoView?.({ block: "nearest" });
  }, [editing]);
  const close = () => {
    setEditing(false);
    setPassword("");
    save.setError(null);
  };
  const save = useAction(async () => {
    const next = await client.call("signin-settings-change", {
      body: { home_password: !settings?.home_password, current_password: password },
    });
    setSettings(next);
    close();
  });
  useLayoutEffect(() => {
    if (!save.error) return;
    group.current?.scrollIntoView?.({ block: "nearest" });
    actions.current?.scrollIntoView?.({ block: "nearest" });
  }, [save.error]);
  const control = homePasswordControl(settings);
  if (settings && !control) return children;
  // Place the actions below Security only once, after the first read settles.
  const loading = !settings && !loadError;
  return (
    <>
      <section className="set-section" aria-labelledby="home-security">
        <h2 className="set-lbl" id="home-security">
          Security
        </h2>
        {loading && <p className="set-hint loading">Loading…</p>}
        <ErrorText error={loadError} onRetry={load} />
        {control && (
          <div className="set-cells" ref={group} tabIndex={-1}>
            <SwitchRow
              label={S.settings.homePassword}
              hint={S.settings[control.hint ?? control.note]}
              on={control.on}
              disabled={control.disabled || editing || !!loadError}
              onToggle={() => setEditing(true)}
            />
            {editing && (
              <form
                className="set-form"
                aria-label={S.settings.homePassword}
                onSubmit={(e) => {
                  e.preventDefault();
                  if (password) void save.run();
                }}
              >
                {!control.on && (
                  <p className="set-hint" id="home-warning">
                    <strong className="set-ink">{S.settings.homeWarning}</strong>
                  </p>
                )}
                <TextField
                  id="home-password"
                  aria-describedby={control.on ? undefined : "home-warning"}
                  label="Current password"
                  type="password"
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                />
                <div className="set-password-error">
                  <ErrorText error={save.error} />
                </div>
                <div className="set-row" ref={actions}>
                  <Button type="submit" variant="pri" disabled={!password} busy={save.busy}>
                    {control.on ? "Turn off" : "Turn on"}
                  </Button>
                  <Button type="button" variant="sec" disabled={save.busy} onClick={close}>
                    Cancel
                  </Button>
                </div>
              </form>
            )}
          </div>
        )}
        {control?.detail && <p className="set-note">{S.settings[control.detail]}</p>}
        {control?.warn && !editing && <p className="set-note">{S.settings.homeWarning}</p>}
      </section>
      {!loading && children}
    </>
  );
}
