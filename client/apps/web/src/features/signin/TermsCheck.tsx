import type { Output } from "@cadenza/app-transport";

type Legal = Output<"version">["legal"];

/** First run's "I accept the terms" box, linking the server's terms and privacy policy. */
export function TermsCheck({ legal, checked, onChange }: { legal?: Legal; checked: boolean; onChange: (on: boolean) => void }) {
  return (
    <div className="field check">
      <input id="terms" type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} required />
      <label htmlFor="terms">
        I accept the{" "}
        <a href={legal?.terms_url} target="_blank" rel="noreferrer">
          terms of service
        </a>
        {legal?.privacy_url && (
          <>
            {" "}
            and have read the{" "}
            <a href={legal.privacy_url} target="_blank" rel="noreferrer">
              privacy policy
            </a>
          </>
        )}
        .
      </label>
    </div>
  );
}
