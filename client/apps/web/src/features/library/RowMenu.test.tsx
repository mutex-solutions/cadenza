import { fireEvent, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { RowMenu } from "./RowMenu.tsx";

const item = (author: string) => ({ id: "c_1", title: "Plan", author, status: "active", kind: "post" }) as unknown as LibraryItem;

afterEach(() => history.replaceState(null, "", "/"));

describe("a row's menu", () => {
  it("reports a copy someone sent you, through Shared with you", async () => {
    renderWith(<RowMenu item={item("shared")} />, makeServices({}).services);
    fireEvent.click(screen.getByRole("button"));
    fireEvent.click(await screen.findByRole("menuitem", { name: "Report" }));
    expect(location.pathname + location.search).toBe("/shared?report=c_1");
  });

  it("offers no Report on your own work", async () => {
    renderWith(<RowMenu item={item("owner")} />, makeServices({}).services);
    fireEvent.click(screen.getByRole("button"));
    await screen.findByRole("menuitem", { name: /Copy link/ });
    expect(screen.queryByRole("menuitem", { name: "Report" })).toBeNull();
  });
});
