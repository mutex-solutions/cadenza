import { useState } from "react";
import { navigate } from "../../app/router.tsx";
import { OpenFileDialog } from "./fileshare/OpenFileDialog.tsx";
import { NEW_CANVAS_PATH } from "./paths.ts";
import { Menu } from "./ui/Menu.tsx";
import { chooseFilesToUpload } from "./upload/uploadRequests.ts";

/** The + menu (plan §5.2): start a canvas, upload files, or open a .cadenza file. */
export function AddMenu() {
  const [opening, setOpening] = useState(false);
  return (
    <>
      <Menu
        label="Add a canvas or files"
        text="+"
        items={[
          { label: "New canvas", hint: "n", onSelect: () => navigate(NEW_CANVAS_PATH) },
          { label: "Upload files", hint: "u", onSelect: chooseFilesToUpload },
          { label: "Open a .cadenza file", sub: "An artifact someone exported for you", onSelect: () => setOpening(true) },
        ]}
      />
      {opening && <OpenFileDialog onClose={() => setOpening(false)} />}
    </>
  );
}
