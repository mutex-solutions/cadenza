import { useState } from "react";
import { dayText } from "@cadenza/app-state";
import type { Input, Output } from "@cadenza/app-transport";
import { AuthPage, Button, ErrorText, useAction } from "@cadenza/ui-web";
import { CHECKING, useHumanCheck } from "../../app/humanCheck.tsx";
import { useServices } from "../../app/services.tsx";
import { Check, Field, Problems, useChecked } from "./fields.tsx";

const EMPTY: Input<"report-counter"> = {
  name: "",
  email: "",
  address: "",
  details: "",
  good_faith_mistake: false,
  consent_jurisdiction: false,
  signature: "",
  sender_shown: true, // as the first paragraph of the form says
};

/** The counter-notice form, for the person whose content a report took down (no sign-in). */
export default function CounterPage() {
  const { client } = useServices();
  const [id, setID] = useState(() => new URLSearchParams(location.search).get("id") ?? "");
  const [form, setForm] = useState(EMPTY);
  const [sent, setSent] = useState<Output<"report-counter"> | null>(null);
  const set = (patch: Partial<Input<"report-counter">>) => setForm((f) => ({ ...f, ...patch }));
  const human = useHumanCheck("counter");
  const action = useAction(async () => {
    const turnstile = (await human.ready()) ?? "";
    try {
      setSent(await client.call("report-counter", { params: { id: id.trim() }, body: { ...form, turnstile } }));
    } finally {
      human.reset();
    }
  });
  const { problems, submit } = useChecked(action.run);

  if (sent) {
    return (
      <AuthPage title="Counter-notice received">
        <p className="auth-lede" role="status">
          We pass it on to the person who reported the content. Unless they tell us they went to court, the content can come back on or
          after {dayText(sent.restore_after)}.
        </p>
      </AuthPage>
    );
  }
  return (
    <AuthPage title="Send a counter-notice">
      <p className="auth-lede">
        If content you posted was taken down by mistake, tell us here. The reporter will see what you write, with your name, email, postal
        address and signature.
      </p>
      <form className="form" noValidate onSubmit={submit}>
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
        <Problems list={problems} />
        <ErrorText error={human.formError(action.error)} />
        {human.widget}
        <Button variant="pri" block type="submit" busy={action.busy}>
          {human.checking ? CHECKING : action.busy ? "Sending…" : "Send counter-notice"}
        </Button>
      </form>
    </AuthPage>
  );
}
