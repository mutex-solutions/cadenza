import { LateMenu } from "../../app/LateMenu.tsx";
import { lazy } from "../../app/lazy.ts";
import "./ui/iconButton.css";

const Items = lazy(() => import("./AddMenuItems.tsx").then((m) => ({ default: m.AddMenuItems })));

/** The + menu: start a canvas, upload files, open a .cadenza file, or open a link. */
export function AddMenu() {
  return (
    <LateMenu label="Add a canvas or files" menu={Items} wrapClass="cz-menu-wrap" buttonClass="cz-icon-btn">
      +
    </LateMenu>
  );
}
