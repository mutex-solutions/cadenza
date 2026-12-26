import { Fragment } from "react";

/** A command or path to type. A name with a hyphen stays on one line; a long path may break. */
export function Command({ children }: { children: string }) {
  return (
    <code className="cmd">
      {children.split(" ").map((word, i) => (
        <Fragment key={i}>
          {i > 0 && " "}
          {word.includes("-") && !word.startsWith("~") ? <span>{word}</span> : word}
        </Fragment>
      ))}
    </code>
  );
}
