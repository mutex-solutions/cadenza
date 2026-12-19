import type { ComponentType } from "react";

/** What a screen gets from its address: the `:name` parts, and the rest after a `*`. */
export interface RouteProps {
  params: Record<string, string>;
}

/**
 * One screen the shell can show. Features list theirs in a FeatureRoutes.
 * - "library": the full-page library (the landing page).
 * - "sidebar": the screen sits beside the one sidebar, shown or hidden (the artifact).
 * - "page": a page of its own with a "‹ Library" bar and no sidebar (Settings, as in the mock).
 */
export interface RouteDef {
  name: string;
  /** "/", "/a/:id", "/settings/*" ("*" keeps the rest as params["*"]). */
  pattern: string;
  frame: "library" | "sidebar" | "page";
  /** Anyone may open it without signing in (the hosted report forms); shown outside the shell. */
  public?: boolean;
  /** Use React.lazy for anything that isn't the first screen (bundle budget). */
  component: ComponentType<RouteProps>;
}

/** Old addresses and where they go now (ADR-0007: old links redirect). */
export interface Redirect {
  from: string;
  to: string;
}

/**
 * What one feature adds to the app: its screens and the old addresses that
 * now lead to them. Each feature exports one from `features/<name>/routes.ts`
 * and app/routes.ts lists it.
 */
export interface FeatureRoutes {
  routes: readonly RouteDef[];
  redirects?: readonly Redirect[];
}

/** Joins the features' lists, in order: the first route that fits a path wins. */
export function combine(features: readonly FeatureRoutes[]): { routes: RouteDef[]; redirects: Redirect[] } {
  return {
    routes: features.flatMap((f) => f.routes),
    redirects: features.flatMap((f) => f.redirects ?? []),
  };
}

export interface Match {
  route: RouteDef;
  params: Record<string, string>;
}

function decode(part: string): string | null {
  try {
    return decodeURIComponent(part);
  } catch {
    return null;
  }
}

/**
 * Matches a path against one pattern; null when it doesn't fit.
 * @internal Exported for its tests.
 */
export function matchPattern(pattern: string, path: string): Record<string, string> | null {
  const want = pattern.split("/").filter(Boolean);
  const got = path.split("/").filter(Boolean);
  const params: Record<string, string> = {};
  for (let i = 0; i < want.length; i++) {
    const w = want[i] as string;
    if (w === "*") {
      params["*"] = got.slice(i).join("/");
      return params;
    }
    const g = got[i];
    if (g === undefined) return null;
    if (w.startsWith(":")) {
      const v = decode(g);
      if (v === null) return null;
      params[w.slice(1)] = v;
    } else if (w !== g) return null;
  }
  return got.length === want.length ? params : null;
}

/** The first route whose pattern fits the path. */
export function matchRoute(routes: readonly RouteDef[], path: string): Match | null {
  for (const route of routes) {
    const params = matchPattern(route.pattern, path);
    if (params) return { route, params };
  }
  return null;
}

/** Where an old address goes now, with its parts carried over; null when it isn't an old address. */
export function redirectFor(redirects: readonly Redirect[], path: string): string | null {
  for (const r of redirects) {
    const params = matchPattern(r.from, path);
    if (!params) continue;
    return r.to.replace(/:(\w+)/g, (_, k: string) => encodeURIComponent(params[k] ?? "")).replace("*", params["*"] ?? "");
  }
  return null;
}
