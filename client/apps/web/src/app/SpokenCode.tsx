import { spellCode } from "@cadenza/app-state";

/** A code to compare or type, which a screen reader says character by character instead of as a word. */
export function SpokenCode({ code, className }: { code: string; className?: string }) {
  return (
    <>
      <b className={className} aria-hidden="true">
        {code}
      </b>
      {/* Not selectable: copying the code must not bring the spelled one along. */}
      <span className="sr-only spelled">{spellCode(code)}</span>
    </>
  );
}
