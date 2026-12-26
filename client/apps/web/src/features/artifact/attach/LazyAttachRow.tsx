import { Suspense, type ComponentProps } from "react";
import { lazy } from "../../../app/lazy.ts";
import { AttachButton } from "./AttachButton.tsx";
import type Row from "./AttachRow.tsx";

const AttachRow = lazy(() => import("./AttachRow.tsx"));

/** The Attach row, loaded with the first form that shows it; its button keeps the place meanwhile. */
export function LazyAttachRow(props: ComponentProps<typeof Row>) {
  return (
    <Suspense
      fallback={
        <div className="cz-attach">
          <AttachButton off />
        </div>
      }
    >
      <AttachRow {...props} />
    </Suspense>
  );
}
