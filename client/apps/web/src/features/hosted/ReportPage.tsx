import { useState } from "react";
import { versionIn } from "@cadenza/app-state";
import type { Input, Output } from "@cadenza/app-transport";
import { AuthPage, Button, ErrorText, Select, useAction } from "@cadenza/ui-web";
import { CHECKING, useHumanCheck } from "../../app/humanCheck.tsx";
import { useServices } from "../../app/services.tsx";
import { Check, Field, Problems, useChecked } from "./fields.tsx";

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
  const [from] = useState(() => {
    const q = new URLSearchParams(location.search);
    return { url: q.get("url") ?? "", version: versionIn(q) };
  });
  const [form, setForm] = useState<Input<"report">>({ ...EMPTY, url: from.url });
  const [sent, setSent] = useState<Output<"report"> | null>(null);
  const set = (patch: Partial<Input<"report">>) => setForm((f) => ({ ...f, ...patch }));
  const copyright = form.reason === "copyright";
  const human = useHumanCheck("report");
  const action = useAction(async () => {
    const body = copyright ? form : { ...form, good_faith: undefined, accurate: undefined, signature: undefined };
    const turnstile = await human.ready();
    try {
      setSent(await client.call("report", { body: { ...body, version: form.url === from.url ? from.version : undefined, turnstile } }));
    } finally {
      human.reset();
    }
  });
  const { problems, submit } = useChecked(action.run);

  if (sent?.status === "counted") {
    return (
      <AuthPage title="Already being looked at">
        <p className="auth-lede" role="status">
          We have many reports about this page and are looking at it. Yours was counted, but what you wrote was not kept, so you won't get a
          reply.
        </p>
      </AuthPage>
    );
  }
  if (sent) {
    return (
      <AuthPage title="Report received">
        <p className="auth-lede" role="status">
          Thank you. Its number is <code className="report-id">{sent.id}</code>; we reply to the email you gave. Nothing is removed until we
          have looked at it.
        </p>
      </AuthPage>
    );
  }
  return (
    <AuthPage title="Report content">
      <p className="auth-lede">Tell us what is wrong with a page or file on this server.</p>
      <form className="form" noValidate onSubmit={submit}>
        <Field id="rp-url" label="Address of the content" type="url" value={form.url} onChange={(url) => set({ url })} />
        <Select
          id="rp-reason"
          label="What is wrong"
          required
          value={form.reason}
          onChange={(reason) => set({ reason })}
          options={[{ value: "", label: "Choose one" }, ...REASONS]}
        />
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
        <Problems list={problems} />
        <ErrorText error={human.formError(action.error)} />
        {human.widget}
        <Button variant="pri" block type="submit" busy={action.busy}>
          {human.checking ? CHECKING : action.busy ? "Sending…" : "Send report"}
        </Button>
      </form>
    </AuthPage>
  );
}
