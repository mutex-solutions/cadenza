/**
 * A name changed in place in Settings → Sharing: it saves when you leave the field and says so, and an emptied
 * name goes back to what it was, with a line saying why.
 */
import { useState, type ReactNode } from "react";
import { composing, ErrorText, useAction } from "@cadenza/ui-web";

export function NameField({
  value,
  label,
  placeholder,
  save,
  children,
}: {
  /** The saved name. */
  value: string;
  label: string;
  placeholder?: string;
  save: (name: string) => Promise<unknown>;
  /** What sits under the name, above its messages. */
  children?: ReactNode;
}) {
  const [name, setName] = useState(value);
  const [note, setNote] = useState<"saved" | "empty">();
  const rename = useAction(async (next: string) => {
    await save(next);
    setName(next);
    setNote("saved");
  });
  const leave = () => {
    const next = name.trim().normalize();
    if (next && next !== value) return void rename.run(next);
    setName(value);
    if (!next && value) setNote("empty");
  };
  return (
    <>
      <input
        className="field set-name"
        aria-label={label}
        placeholder={placeholder}
        value={name}
        onChange={(e) => {
          setName(e.target.value);
          setNote(undefined);
        }}
        onKeyDown={(e) => e.key === "Enter" && !composing(e.nativeEvent) && e.currentTarget.blur()}
        onBlur={leave}
      />
      {children}
      {note === "saved" && <small role="status">Name saved</small>}
      {note === "empty" && <small role="alert">Enter a name. It is still called {value}.</small>}
      <ErrorText error={rename.error} />
    </>
  );
}
