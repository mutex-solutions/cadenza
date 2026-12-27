// Editing a page and inserting in a note share the same lazy block picker.
import { Suspense, useEffect, useRef, useState } from "react";
import type { Target } from "../features/templates/refill.ts";
import { useFeature } from "./useFeature.ts";
import { lazy } from "./lazy.ts";
const BlockDialog = lazy(() => import("../features/templates/BlockDialog.tsx"));
export function BlockButton(target: Target) {
  const enabled = useFeature("templates");
  const [opened, open] = useState<Target>();
  const note = "insert" in target;
  const inserted = useRef<() => void>(undefined);
  // The dialog gives the focus back to this button as it goes; only then can the text have it.
  useEffect(() => {
    if (opened) return;
    inserted.current?.();
    inserted.current = undefined;
  }, [opened]);
  if (!enabled) return null;
  const put = (t: Target): Target =>
    "insert" in t
      ? {
          id: t.id,
          insert: (file, label) => {
            t.insert(file, label);
            inserted.current = t.inserted;
          },
        }
      : t;
  if (!note && !target.post.attachments?.[0]?.template) return null;
  return (
    <>
      <button type="button" className={note ? undefined : "cz-link"} onClick={() => open(put(target))}>
        {note ? "Add a block" : "Edit"}
      </button>
      <Suspense fallback={null}>{opened && <BlockDialog target={opened} close={() => open(undefined)} />}</Suspense>
    </>
  );
}
