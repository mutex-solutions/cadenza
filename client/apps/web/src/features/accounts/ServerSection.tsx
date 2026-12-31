import { agoText, fileSize } from "@cadenza/app-state";
import type { Check, ServerStatus, Version } from "@cadenza/app-transport/api";
import { ErrorText } from "@cadenza/ui-web";
import { ServerMode } from "./ServerMode.tsx";
import { UpdateCheckSection } from "./UpdateCheckSection.tsx";
import { useAdminStatus } from "./useAdminStatus.ts";
import { useAdminVersion } from "./useAdminVersion.ts";

/** Version lists the methods offered to members, not the SSO-only switch. */
function signupSummary(v: Version): string {
  if (v.mode === "local") return "Only you";
  if (v.signup === "open") return "Open";
  if (!v.signin_methods?.includes("sso")) return "Invite only";
  return v.signin_methods.includes("email") ? "Invite or company SSO" : "Company SSO";
}

function ValueRow({ label, value, mono, bad }: { label: string; value: string; mono?: boolean; bad?: boolean }) {
  return (
    <li className="set-cell">
      <span className="set-tx">
        <span className="set-ink">{label}</span>
      </span>
      <span className={`set-value${mono ? " mono" : ""}${bad ? " bad" : ""}`}>{value}</span>
    </li>
  );
}

/**
 * What one health check says, in words.
 * @internal Exported for its tests.
 */
export function checkText(c: Check): { text: string; bad: boolean } {
  if (!c.configured) return { text: "Not set up", bad: false };
  const detail = c.detail ? ` · ${c.detail}` : "";
  return c.ok ? { text: `Working${detail}`, bad: false } : { text: `Failing${detail}`, bad: true };
}

/**
 * How the last email went. An older server says only that email is set up, which is no proof that it works.
 * @internal Exported for its tests.
 */
export function emailText(c: Check, now = Date.now()): { text: string; bad: boolean } {
  if (!c.configured || (!c.ok && !c.at)) return checkText(c);
  const detail = c.detail ? ` · ${c.detail}` : "";
  if (!c.at) return { text: `Configured${detail}`, bad: false };
  return { text: `Last one ${c.ok ? "sent" : "failed"} ${agoText(c.at, now)}${detail}`, bad: !c.ok };
}

/**
 * Whether a server's version is at least min ("0.2.7"); a dev build such as
 * "v0.2.7-3-gabc" counts as its release.
 * @internal Exported for its tests.
 */
export function atLeast(version: string, min: string): boolean {
  const parts = (v: string) => (v.replace(/^v/, "").split(/[-+]/)[0] ?? "").split(".").map((n) => Number.parseInt(n, 10) || 0);
  const a = parts(version);
  const b = parts(min);
  for (let i = 0; i < 3; i++) {
    if ((a[i] ?? 0) !== (b[i] ?? 0)) return (a[i] ?? 0) > (b[i] ?? 0);
  }
  return true;
}

/** An account limit: artifacts and storage, 0 meaning no limit. */
function limitText(q: ServerStatus["quotas"]): string {
  const a = q.max_artifacts > 0 ? `${q.max_artifacts.toLocaleString("en-US")} artifacts` : "Any number of artifacts";
  const b = q.max_bytes > 0 ? `${fileSize(q.max_bytes)} of files` : "no file limit";
  return `${a}, ${b}`;
}

/** Health: email, storage, push and Turnstile (admin-status, v0.2.7 and later). */
function Health({ reloadKey }: { reloadKey: unknown }) {
  const { status, error, reload } = useAdminStatus(reloadKey);
  return (
    <section className="set-section" aria-labelledby="server-health-title">
      <h2 id="server-health-title" className="set-lbl">
        Health
      </h2>
      <ErrorText error={error} onRetry={reload} />
      {status && (
        <ul className="set-cells">
          {(
            [
              ["Email", status.email],
              ["File storage", status.storage],
              ["Phone notifications", status.push],
              ["Human check (Turnstile)", status.turnstile],
            ] as const
          ).map(([label, c]) => {
            const { text, bad } = c === status.email ? emailText(c) : checkText(c);
            return <ValueRow key={label} label={label} value={text} bad={bad} />;
          })}
          {status.fair_use !== undefined && <ValueRow label="Fair use limits" value={status.fair_use ? "On" : "Off"} />}
          <ValueRow label="Default limit per account" value={limitText(status.quotas)} />
        </ul>
      )}
    </section>
  );
}

/** Admin → Server: the mode, the server's health and its advertised configuration. */
export function ServerSection({ onModeChange }: { onModeChange: () => void }) {
  const { version, error, reload } = useAdminVersion();
  return (
    <>
      <ServerMode
        onChange={() => {
          reload();
          onModeChange();
        }}
      />
      {version && atLeast(version.server, "0.2.7") && <Health reloadKey={version} />}
      {version && atLeast(version.server, "0.3.8") && <UpdateCheckSection />}
      <section className="set-section" aria-labelledby="about-server-title">
        <h2 id="about-server-title" className="set-lbl">
          This server
        </h2>
        <ErrorText error={error} onRetry={reload} />
        {version && (
          <ul className="set-cells">
            <ValueRow label="Version" value={version.server} mono />
            {version.signup && <ValueRow label="Sign-up" value={signupSummary(version)} />}
            <ValueRow label="Other servers in this web app" value={version.web_sources ? "On" : "Off"} />
          </ul>
        )}
      </section>
    </>
  );
}
