import { useState, type FormEvent } from "react";
import type { Input, Output } from "@cadenza/app-transport";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { Logo } from "../../components/Icon.tsx";
import { useAction } from "../../lib/useAsync.ts";
import { Check, Field } from "./fields.tsx";

const EMPTY: Input<"report-counter"> = {
  name: "",
  email: "",
  address: "",
  details: "",
  good_faith_mistake: false,
  consent_jurisdiction: false,
  signature: "",
};

/** The counter-notice form, for the person whose content a report took down (no sign-in). */
export default function CounterPage() {
  const { client } = useServices();
  const [id, setID] = useState(() => new URLSearchParams(location.search).get("id") ?? "");
  const [form, setForm] = useState(EMPTY);
  const [sent, setSent] = useState<Output<"report-counter"> | null>(null);
  const set = (patch: Partial<Input<"report-counter">>) => setForm((f) => ({ ...f, ...patch }));
  const action = useAction(async () => {
    setSent(await client.call("report-counter", { params: { id: id.trim() }, body: form }));
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void action.run();
  };

  if (sent) {
    return (
      <div className="auth card" role="status">
        <h1>Counter-notice received</h1>
        <p>
          We pass it on to the person who reported the content. Unless they tell us they went to court, the content can come back on or
          after {new Date(sent.restore_after).toLocaleDateString()}.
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
      <h1>Send a counter-notice</h1>
      <p className="muted">If content you posted was taken down by mistake, tell us here. The reporter will see what you write.</p>
      <form onSubmit={submit}>
        <Field id="cn-id" label="Report number (from the takedown page)" value={id} onChange={setID} />
        <Field
          id="cn-details"
          label="Why the takedown is a mistake"
          multiline
          value={form.details}
          onChange={(details) => set({ details })}
        />
        <Field id="cn-name" label="Your name" value={form.name} onChange={(name) => set({ name })} autoComplete="name" />
        <Field id="cn-email" label="Your email" type="email" value={form.email} onChange={(email) => set({ email })} autoComplete="email" />
        <Field id="cn-address" label="Your postal address" multiline value={form.address} onChange={(address) => set({ address })} />
        <Check id="cn-faith" checked={form.good_faith_mistake} onChange={(good_faith_mistake) => set({ good_faith_mistake })}>
          Under penalty of perjury, I believe in good faith the content was removed by mistake or because it was misidentified.
        </Check>
        <Check id="cn-consent" checked={form.consent_jurisdiction} onChange={(consent_jurisdiction) => set({ consent_jurisdiction })}>
          I consent to the jurisdiction named in the takedown policy and will accept service of process from the person who reported it.
        </Check>
        <Field
          id="cn-signature"
          label="Signature: type your full name"
          value={form.signature}
          onChange={(signature) => set({ signature })}
        />
        <ErrorText error={action.error} />
        <button className="primary" type="submit" disabled={action.busy} style={{ width: "100%" }}>
          {action.busy ? "Sending…" : "Send counter-notice"}
        </button>
      </form>
    </div>
  );
}
