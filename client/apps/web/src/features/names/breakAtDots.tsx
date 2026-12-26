/** Text with a @name in it that breaks after a dot of the name when it needs two lines, not inside a word. */
import { Fragment, type ReactNode } from "react";

export function breakAtDots(text: string): ReactNode {
  return text.split(/\.(?=\w)/).map((part, i) => (
    <Fragment key={i}>
      {i > 0 && (
        <>
          .<wbr />
        </>
      )}
      {part}
    </Fragment>
  ));
}
