/**
 * The field a key is typed into. Its text is hidden by its style: a real password field gets the saved password of this
 * site from Firefox, and Firefox and Chromium offer to save the key, whatever its `autocomplete` says.
 */
import type { ComponentProps, CSSProperties, SyntheticEvent } from "react";
import { cardWords } from "@cadenza/app-state/keys/card";
import { TextField } from "@cadenza/ui-web";

/** What is typed stays in the field, as in a password field. */
const keep = (e: SyntheticEvent) => e.preventDefault();

const hidden = {
  // Here and not in a style sheet: a sheet that didn't load would show the key.
  style: { WebkitTextSecurity: "disc" } as CSSProperties,
  "aria-roledescription": cardWords.secret,
  onCopy: keep,
  onCut: keep,
  onDragStart: keep,
};

export function KeyField(props: ComponentProps<typeof TextField>) {
  const canHide = globalThis.CSS?.supports("-webkit-text-security", "disc");
  return (
    <TextField
      {...props}
      {...(canHide ? hidden : { type: "password" })}
      // "off" also keeps the key out of what a browser writes down to open its tabs again.
      autoComplete="off"
      autoCapitalize="off"
      autoCorrect="off"
      spellCheck={false}
      mono
    />
  );
}
