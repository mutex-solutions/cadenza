import { useState } from "react";
import { navigate } from "../../app/router.tsx";
import { OPEN_LINK_PATH } from "../links/routes.tsx";
import { OpenFileDialog } from "./fileshare/OpenFileDialog.tsx";
import { NEW_CANVAS_PATH } from "./paths.ts";
import { Menu } from "./ui/Menu.tsx";
import { chooseFilesToUpload } from "./upload/uploadRequests.ts";

/** Phones and tablets: a touch screen is where the browser offers the camera for a file input (MP-6). */
function hasCamera(): boolean {
  return typeof matchMedia === "function" && matchMedia("(pointer: coarse)").matches;
}

/** The + menu (plan §5.2): start a canvas, upload files, open a .cadenza file, or open a link. */
export function AddMenu() {
  const [opening, setOpening] = useState(false);
  return (
    <>
      <Menu
        label="Add a canvas or files"
        text="+"
        items={[
          { label: "New canvas", hint: "n", onSelect: () => navigate(NEW_CANVAS_PATH) },
          { label: "Upload files", hint: "u", onSelect: () => chooseFilesToUpload() },
          ...(hasCamera() ? [{ label: "Take a photo or video", onSelect: () => chooseFilesToUpload(true) }] : []),
          { label: "Open a .cadenza file", sub: "An artifact someone exported for you", onSelect: () => setOpening(true) },
          { label: "Open a link", sub: "A Cadenza link someone sent you.", onSelect: () => navigate(OPEN_LINK_PATH) },
        ]}
      />
      {opening && <OpenFileDialog onClose={() => setOpening(false)} />}
    </>
  );
}
