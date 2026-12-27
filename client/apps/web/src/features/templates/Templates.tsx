// One route for managing templates and choosing one for a new page.
import { S } from "@cadenza/strings";
import type { RouteProps } from "../../app/registry.ts";
import { Link } from "../../app/router.tsx";
import { useFeature } from "../../app/useFeature.ts";
import { Paste } from "./Paste.tsx";
import { Item } from "./Item.tsx";
import { Catalog } from "./Catalog.tsx";
import { lazy } from "../../app/lazy.ts";
import "./templates.css";
const PageForm = lazy(() => import("./PageForm.tsx"));

export default function Templates({ params }: RouteProps) {
  const path = params["*"] ?? "";
  const enabled = useFeature("templates");
  const [mode, kind, name] = path.split("/");
  return (
    <div className="tpl" key={path}>
      {enabled ? (
        mode === "paste" ? (
          <Paste />
        ) : mode === "item" && kind && name ? (
          <Item kind={kind} name={name} />
        ) : mode === "new" && name && kind ? (
          <PageForm kind={kind} name={name} />
        ) : (
          <Catalog browse={path.endsWith("browse")} pick={path.startsWith("pick")} />
        )
      ) : (
        <>
          <Link to="/">← Library</Link>
          <p>{S.templates.older}</p>
        </>
      )}
    </div>
  );
}
