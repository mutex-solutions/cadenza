// Editing a page and inserting in a note share the same lazy block picker.
import { Suspense, useState } from "react";
import type { Target } from "../features/templates/BlockDialog.tsx";
import { useFeature } from "./useFeature.ts";
import { lazy } from "./lazy.ts";
const BlockDialog = lazy(() => import("../features/templates/BlockDialog.tsx"));
export function BlockButton(target: Target) {
  const enabled = useFeature("templates");
  const [opened, open] = useState<Target>();
  if (!enabled) return null;
  const note = "insert" in target;
  if (!note && !target.post.attachments?.[0]?.template) return null;
  return (
    <>
      <button type="button" className={note ? undefined : "cz-link"} onClick={() => open(target)}>
        {note ? "Add a block" : "Edit"}
      </button>
      <Suspense fallback={null}>{opened && <BlockDialog target={opened} close={() => open(undefined)} />}</Suspense>
    </>
  );
}
