import { Suspense, type ComponentProps } from "react";
import { attachWords } from "@cadenza/app-state";
import { lazy } from "../../../app/lazy.ts";
import type Row from "./AttachRow.tsx";

const AttachRow = lazy(() => import("./AttachRow.tsx"));

/** The Attach row, loaded with the first form that shows it; its button keeps the place meanwhile. */
export function LazyAttachRow(props: ComponentProps<typeof Row>) {
  return (
    <Suspense
      fallback={
        <div className="cz-attach">
          <button type="button" className="cz-btn" disabled>
            {attachWords.attach}
          </button>
        </div>
      }
    >
      <AttachRow {...props} />
    </Suspense>
  );
}
