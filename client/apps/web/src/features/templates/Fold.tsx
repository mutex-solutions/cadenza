// A part that opens and closes, with the app's chevron instead of the browser's triangle.
import type { ReactNode } from "react";
import { Icon } from "@cadenza/ui-web";
export function Fold({ title, children }: { title: string; children: ReactNode }) {
  return (
    <details>
      <summary>
        <Icon name="chev" size={14} />
        {title}
      </summary>
      {children}
    </details>
  );
}
