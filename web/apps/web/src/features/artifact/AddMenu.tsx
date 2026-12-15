import { navigate } from "../../app/router.tsx";
import { NEW_CANVAS_PATH } from "./paths.ts";
import { Menu } from "./ui/Menu.tsx";
import { chooseFilesToUpload } from "./upload/uploadRequests.ts";

/** The + menu (plan §5.2): start a canvas, or upload files. */
export function AddMenu() {
  return (
    <Menu
      label="Add a canvas or files"
      text="+"
      items={[
        { label: "New canvas", hint: "n", onSelect: () => navigate(NEW_CANVAS_PATH) },
        { label: "Upload files", hint: "u", onSelect: chooseFilesToUpload },
      ]}
    />
  );
}
