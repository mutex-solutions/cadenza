import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import LibraryPage from "../features/library/LibraryPage.tsx";
import { libItem, libPage, makeServices, renderWith } from "./helpers.tsx";

const routes = {
  "GET /v1/library": () => libPage([libItem("t1", { title: "Checkout redesign", needs_you: true, open_questions: 1 }), libItem("t2")]),
  "POST /v1/artifacts/t1/star": () => ({ body: {} }),
};

function queries(f: ReturnType<typeof makeServices>["f"]) {
  return f.of("GET", "/v1/library").map((c) => new URL(c.url, "http://x").searchParams);
}

beforeEach(() => history.replaceState(null, "", "/"));

describe("full-page library", () => {
  it("lists the artifacts with what needs you", async () => {
    const { services } = makeServices(routes);
    renderWith(<LibraryPage />, services);
    expect(await screen.findByRole("link", { name: /^Checkout redesign/ })).toBeTruthy();
    expect(screen.getByRole("link", { name: /^Artifact t2/ })).toBeTruthy();
  });

  it("asks the server again when you search or press a chip", async () => {
    const { services, f } = makeServices(routes);
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.change(screen.getByRole("searchbox", { name: "Find an artifact" }), { target: { value: "checkout" } });
    await waitFor(() => expect(queries(f).some((q) => q.get("q") === "checkout")).toBe(true));
    fireEvent.click(screen.getByRole("button", { name: /^Needs you/ }));
    await waitFor(() => expect(queries(f).some((q) => q.get("need") === "true" && q.get("q") === "checkout")).toBe(true));
  });

  it("stars a row from its ⋯ menu", async () => {
    const { services, f } = makeServices(routes);
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.click(screen.getByRole("button", { name: "Actions for Checkout redesign" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: /Star/ }));
    await waitFor(() => expect(f.of("POST", "/v1/artifacts/t1/star")).toHaveLength(1));
  });
});
