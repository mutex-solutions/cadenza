import { Suspense, useState } from "react";
import { lazy } from "../../app/lazy.ts";
import { createPortal } from "react-dom";
import { MenuItem, MenuPopup, type MenuParts } from "@cadenza/ui-web";
import { navigate } from "../../app/router.tsx";
import { S } from "@cadenza/strings";
import { useFeature } from "../../app/useFeature.ts";
import { useEditorAhead } from "./note/fetchEditor.ts";
import { artifactPath, NEW_CANVAS_PATH } from "./paths.ts";
import { EditorWindow } from "./drawing/EditorWindow.tsx";
import { chooseFilesToUpload } from "./upload/chooseFiles.ts";

// Opening a .cadenza file or a link is rare: their dialogs (and the file reader) load on use.
const OpenFileDialog = lazy(() => import("./fileshare/OpenFileDialog.tsx").then((m) => ({ default: m.OpenFileDialog })));
const OpenLinkDialog = lazy(() => import("../links/OpenLinkDialog.tsx").then((m) => ({ default: m.OpenLinkDialog })));

/** Phones and tablets: a touch screen is where the browser offers the camera for a file input. */
function hasCamera(): boolean {
  return typeof matchMedia === "function" && matchMedia("(pointer: coarse)").matches;
}

/** What the + menu offers, and the dialogs it opens. */
export function AddMenuItems(menu: MenuParts) {
  const templates = useFeature("templates", menu.open);
  const enabled = useFeature("drawings", menu.open);
  const [drawing, draw] = useState(false);
  const [opening, setOpening] = useState<"file" | "link">();
  useEditorAhead(!!menu.open);
  return (
    <>
      <MenuPopup {...menu}>
        {(close) => {
          // Focus goes back first: a dialog the item opens returns it there.
          const run = (f: () => void) => () => {
            close();
            f();
          };
          return (
            <>
              <MenuItem hotkey="n" onSelect={run(() => navigate(NEW_CANVAS_PATH))}>
                New note
              </MenuItem>
              <MenuItem hotkey="u" onSelect={run(() => chooseFilesToUpload())}>
                Upload files
              </MenuItem>
              {templates && <MenuItem onSelect={run(() => navigate("/templates/pick"))}>From a template</MenuItem>}
              {enabled && <MenuItem onSelect={run(() => draw(true))}>{S.libraryLater.newDrawing}</MenuItem>}
              {hasCamera() && <MenuItem onSelect={run(() => chooseFilesToUpload(true))}>Take a photo or video</MenuItem>}
              <MenuItem hint="An artifact someone exported for you" onSelect={run(() => setOpening("file"))}>
                Open a .cadenza file
              </MenuItem>
              <MenuItem hint="A Cadenza link someone sent you." onSelect={run(() => setOpening("link"))}>
                Open a link
              </MenuItem>
            </>
          );
        }}
      </MenuPopup>
      {/* In <body>: the header's backdrop-filter would pin the dialog to the header instead of the window. */}
      {drawing && (
        <EditorWindow
          start={{ title: "", resolve: async () => "" }}
          close={(id, share) => {
            draw(false);
            if (id) navigate(artifactPath(id) + (share ? "?do=share" : ""));
          }}
        />
      )}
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
