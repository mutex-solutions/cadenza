import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { DeleteDialog } from "./DeleteDialog.tsx";

describe("DeleteDialog", () => {
  it("says public copies stay until they are removed, and where", () => {
    renderWith(<DeleteDialog title="Plan" onClose={() => {}} onDelete={async () => {}} />, makeServices({}).services);
    expect(screen.getByText(/Public copies stay until you remove them, in Share now or in Settings → Sharing later\./)).toBeTruthy();
  });
});
