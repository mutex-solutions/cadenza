import { useState, type FormEvent } from "react";
import type { Input, Output } from "@cadenza/app-transport";
import { ErrorText, Logo, useAction } from "@cadenza/ui-web";
import { useHumanCheck } from "../../app/humanCheck.tsx";
import { useServices } from "../../app/services.tsx";
import { Check, Field } from "./fields.tsx";

const REASONS: { value: string; label: string }[] = [
  { value: "copyright", label: "It copies my copyrighted work (takedown notice)" },
  { value: "malware", label: "It spreads malware" },
  { value: "phishing", label: "It is phishing: it asks for passwords or payment details" },
  { value: "illegal", label: "It is illegal for another reason" },
  { value: "harassment", label: "It harasses or threatens someone" },
  { value: "other", label: "Something else" },
];

const EMPTY: Input<"report"> = { url: "", reason: "", name: "", email: "", details: "" };

/** The public report form: a takedown notice or an abuse report (anyone, no sign-in). */
export default function ReportPage() {
  const { client } = useServices();
  const [form, setForm] = useState<Input<"report">>({ ...EMPTY, url: new URLSearchParams(location.search).get("url") ?? "" });
  const [sent, setSent] = useState<Output<"report"> | null>(null);
  const set = (patch: Partial<Input<"report">>) => setForm((f) => ({ ...f, ...patch }));
  const copyright = form.reason === "copyright";
  const human = useHumanCheck("report");
  const action = useAction(async () => {
    const body = copyright ? form : { ...form, good_faith: undefined, accurate: undefined, signature: undefined };
    try {
      setSent(await client.call("report", { body: { ...body, turnstile: human.token } }));
    } finally {
      human.reset();
    }
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void action.run();
  };

  if (sent) {
    return (
      <div className="auth card" role="status">
        <h1>Report received</h1>
        <p>
          Thank you. Its number is <code>{sent.id}</code>; we reply to the email you gave. Nothing is removed until we have looked at it.
        </p>
      </div>
    );
  }
  return (
    <div className="auth card">
      <span className="brand">
        <Logo size={28} />
        Cadenza
      </span>
      <h1>Report content</h1>
      <p className="muted">Tell us what is wrong with a page or file on this server. We read every report.</p>
      <form onSubmit={submit}>
        <Field id="rp-url" label="Address of the content" type="url" value={form.url} onChange={(url) => set({ url })} />
        <div className="field">
          <label htmlFor="rp-reason">What is wrong</label>
          <select id="rp-reason" value={form.reason} onChange={(e) => set({ reason: e.target.value })} required>
            <option value="" disabled>
              Choose one
            </option>
            {REASONS.map((r) => (
              <option key={r.value} value={r.value}>
                {r.label}
              </option>
            ))}
          </select>
        </div>
        <Field
          id="rp-details"
          label={copyright ? "Which work it copies, and where the original is" : "Details"}
          multiline
          value={form.details}
          onChange={(details) => set({ details })}
        />
        <Field id="rp-name" label="Your name" value={form.name} onChange={(name) => set({ name })} autoComplete="name" />
        <Field id="rp-email" label="Your email" type="email" value={form.email} onChange={(email) => set({ email })} autoComplete="email" />
        {copyright && (
          <>
            <Check id="rp-faith" checked={!!form.good_faith} onChange={(good_faith) => set({ good_faith })}>
              I believe in good faith that this use is not authorised by the copyright owner, its agent or the law.
            </Check>
            <Check id="rp-accurate" checked={!!form.accurate} onChange={(accurate) => set({ accurate })}>
              The information in this notice is accurate and, under penalty of perjury, I am the owner of the right or authorised to act for
              the owner.
            </Check>
            <Field
              id="rp-signature"
              label="Signature: type your full name"
              value={form.signature ?? ""}
              onChange={(signature) => set({ signature })}
            />
          </>
        )}
        {human.widget}
        {human.error && <p className="error">{human.error}</p>}
        <ErrorText error={action.error} />
        <button className="primary" type="submit" disabled={action.busy || (human.needed && !human.token)} style={{ width: "100%" }}>
          {action.busy ? "Sending…" : "Send report"}
        </button>
      </form>
    </div>
  );
}
