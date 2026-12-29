// One route for managing templates and choosing one for a new page.
import { useCallback, useEffect, useState } from "react";
import { askServerHas, heardHas } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { ErrorText } from "@cadenza/ui-web";
import type { RouteProps } from "../../app/registry.ts";
import { Link } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { useRetryWhenBack } from "../artifact/useRetryWhenBack.ts";
import { Paste } from "./Paste.tsx";
import { Item } from "./Item.tsx";
import { Catalog } from "./Catalog.tsx";
import { lazy, LoadingBoundary } from "../../app/lazy.ts";
import "./templates.css";
const PageForm = lazy(() => import("./PageForm.tsx"));

/** Whether the server has templates: undefined until it has said so, with the error when it can't be asked. */
function useHasTemplates() {
  const { client } = useServices();
  const enabled = heardHas(client, "templates");
  const [{ error }, answered] = useState<{ error?: unknown }>({});
  const ask = useCallback(() => {
    if (heardHas(client, "templates") !== undefined) return;
    askServerHas(client, "templates").then(
      () => answered({}),
      (error: unknown) => answered({ error }),
    );
  }, [client]);
  useEffect(ask, [ask]);
  useRetryWhenBack(!!error, ask);
  return { enabled, error, ask };
}

export default function Templates({ params }: RouteProps) {
  const path = params["*"] ?? "";
  const { enabled, error, ask } = useHasTemplates();
  const [mode, kind, name] = path.split("/");
  return (
    <div className="tpl" key={path}>
      {enabled ? (
        mode === "paste" ? (
          <Paste />
        ) : mode === "item" && kind && name ? (
          <Item kind={kind} name={name} />
        ) : mode === "new" && name && kind ? (
          <LoadingBoundary fallback={<p className="muted lib-msg">{S.app.loading}</p>}>
            <PageForm kind={kind} name={name} />
          </LoadingBoundary>
        ) : (
          <Catalog browse={path.endsWith("browse")} pick={path.startsWith("pick")} />
        )
      ) : (
        <>
          <Link to="/">← Library</Link>
          {enabled === false ? <p>{S.templates.older}</p> : error ? <ErrorText error={error} onRetry={ask} /> : <p>{S.app.loading}</p>}
        </>
      )}
    </div>
  );
}
