import { ApiError } from "@cadenza/app-transport";
import { fireEvent, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { AttachedFiles } from "./AttachedFiles.tsx";

it("says that a file wasn't added when there was no connection", async () => {
  const { services } = makeServices({});
  services.upload = () => Promise.reject(new ApiError("offline", "The server didn't answer, so this may have gone through.", 0));
  const onChange = vi.fn();
  renderWith(<AttachedFiles files={[]} onChange={onChange} />, services);
  const input = document.querySelector("input[type=file]")!;
  fireEvent.change(input, { target: { files: [new File(["x"], "plan.pdf", { type: "application/pdf" })] } });
  expect((await screen.findByRole("alert")).textContent).toMatch(/^The file wasn't added: there was no connection to the server/);
  expect(onChange).not.toHaveBeenCalled();
});
