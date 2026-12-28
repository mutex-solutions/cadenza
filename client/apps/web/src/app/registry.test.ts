import { describe, expect, it } from "vitest";
import { artifactAction, requestedAction } from "./actions.ts";
import { combine, matchPattern, matchRoute, redirectFor } from "./registry.ts";
import { artifactPath, draftPath } from "./router.tsx";
import { REDIRECTS, ROUTES } from "./routes.ts";

describe("route registry", () => {
  it.each([
    ["/", "library", {}],
    ["/a/t_81", "artifact", { id: "t_81" }],
    ["/a/a%20b", "artifact", { id: "a b" }],
    ["/settings", "settings", { "*": "" }],
    ["/settings/licences", "licences", {}],
    ["/settings/machines", "settings", { "*": "machines" }],
    ["/settings/access/levels", "settings", { "*": "access/levels" }],
  ])("matches %s", (path, name, params) => {
    const m = matchRoute(ROUTES, path);
    expect(m?.route.name).toBe(name);
    expect(m?.params).toEqual(params);
  });

  it.each(["/a", "/a/x/y", "/a/%E0%A4%A", "/nope", "/t/x"])("finds no screen at %s", (path) => {
    expect(matchRoute(ROUTES, path)).toBeNull();
  });

  it.each(["__proto__", "constructor", "toString", "%5F_proto__"])("finds no artifact called %s", (id) => {
    for (const path of [`/a/${id}`, `/a/${id}/edit`, `/new/${id}`, `/sources/s1/a/${id}`]) expect(matchRoute(ROUTES, path)).toBeNull();
  });

  it("matches patterns exactly", () => {
    expect(matchPattern("/x/:id", "/x/1/")).toEqual({ id: "1" });
    expect(matchPattern("/x/:id", "/y/1")).toBeNull();
  });

  it("sends old addresses to the new ones", () => {
    expect(redirectFor(REDIRECTS, "/t/t_81")).toBe("/a/t_81");
    expect(redirectFor(REDIRECTS, "/t/a%20b")).toBe("/a/a%20b");
    expect(redirectFor(REDIRECTS, "/archived")).toBe("/");
    expect(redirectFor(REDIRECTS, "/machines")).toBe("/settings/clients");
    expect(redirectFor(REDIRECTS, "/settings/reports")).toBe("/admin/reports");
    expect(redirectFor(REDIRECTS, "/a/x")).toBeNull();
  });

  it("keeps the library in the first load and the rest lazy", () => {
    const lazyOnes = ROUTES.filter((r) => (r.component as { $$typeof?: symbol }).$$typeof === Symbol.for("react.lazy")).map((r) => r.name);
    expect(lazyOnes).toEqual([
      "templates",
      "artifact",
      "edit",
      "new-canvas",
      "new-canvas-draft",
      "licences",
      "settings",
      "report",
      "report-counter",
      "open-link",
      "shared",
      "connect",
      "admin",
      "signin-preview",
      "source-artifact",
      "source-edit",
      "source-draft",
      "source-callback",
    ]);
  });
});

describe("artifact actions", () => {
  it("opens an artifact with a dialog in the address, and reads it back", () => {
    expect(artifactPath("a b")).toBe("/a/a%20b");
    expect(draftPath("d 1")).toBe("/new/d%201");
    expect(artifactAction("t1", "share")).toBe("/a/t1?do=share");
    expect(requestedAction("?do=delete")).toBe("delete");
    expect(requestedAction("?do=launch")).toBeNull();
    expect(requestedAction("")).toBeNull();
  });
});

describe("feature route lists", () => {
  it("joins features in order, with their redirects", () => {
    const A = () => null;
    const joined = combine([
      { routes: [{ name: "a", pattern: "/x/:id", frame: "sidebar", component: A }], redirects: [{ from: "/old", to: "/x/1" }] },
      { routes: [{ name: "b", pattern: "/x/*", frame: "sidebar", component: A }] },
    ]);
    expect(joined.routes.map((r) => r.name)).toEqual(["a", "b"]);
    expect(matchRoute(joined.routes, "/x/1")?.route.name).toBe("a");
    expect(matchRoute(joined.routes, "/x/1/2")?.route.name).toBe("b");
    expect(redirectFor(joined.redirects, "/old")).toBe("/x/1");
  });
});
