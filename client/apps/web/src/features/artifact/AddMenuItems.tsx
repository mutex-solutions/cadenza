import { Suspense, useState } from "react";
import { lazy } from "../../app/lazy.ts";
import { createPortal } from "react-dom";
import type { MenuParts } from "@cadenza/ui-web";
import { navigate } from "../../app/router.tsx";
import { NEW_CANVAS_PATH } from "./paths.ts";
import { MenuList } from "./ui/Menu.tsx";
import { chooseFilesToUpload } from "./upload/uploadRequests.ts";

// Opening a .cadenza file or a link is rare: their dialogs (and the file reader) load on use.
const OpenFileDialog = lazy(() => import("./fileshare/OpenFileDialog.tsx").then((m) => ({ default: m.OpenFileDialog })));
const OpenLinkDialog = lazy(() => import("../links/OpenLinkDialog.tsx").then((m) => ({ default: m.OpenLinkDialog })));

/** Phones and tablets: a touch screen is where the browser offers the camera for a file input. */
function hasCamera(): boolean {
  return typeof matchMedia === "function" && matchMedia("(pointer: coarse)").matches;
}

/** What the + menu offers, and the dialogs it opens. */
export function AddMenuItems(menu: MenuParts) {
  const [opening, setOpening] = useState<"file" | "link">();
  return (
    <>
      <MenuList
        {...menu}
        items={[
          { label: "New canvas", hint: "n", onSelect: () => navigate(NEW_CANVAS_PATH) },
          { label: "Upload files", hint: "u", onSelect: () => chooseFilesToUpload() },
          ...(hasCamera() ? [{ label: "Take a photo or video", onSelect: () => chooseFilesToUpload(true) }] : []),
          { label: "Open a .cadenza file", sub: "An artifact someone exported for you", onSelect: () => setOpening("file") },
          { label: "Open a link", sub: "A Cadenza link someone sent you.", onSelect: () => setOpening("link") },
        ]}
      />
      {/* In <body>: the header's backdrop-filter would pin the dialog to the header instead of the window. */}
      {opening &&
        createPortal(
          <Suspense fallback={null}>
            {opening === "file" ? (
              <OpenFileDialog onClose={() => setOpening(undefined)} />
            ) : (
              <OpenLinkDialog onClose={() => setOpening(undefined)} />
            )}
          </Suspense>,
          document.body,
        )}
    </>
  );
}
