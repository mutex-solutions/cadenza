import { ApiError } from "@cadenza/app-transport";
import { expect, it } from "vitest";
import { notAdded } from "./notAdded.ts";

const picture = { type: "image/png" };
const lost = new ApiError("offline", "The server didn't answer, so this may have gone through.", 0);
const said = (files: { type: string }[], offline = true) => (notAdded(lost, files, offline) as Error).message;

it("says that what had no connection wasn't added", () => {
  expect(said([picture])).toBe("The picture wasn't added: there was no connection to the server. Add it again once you're connected.");
  expect(said([picture, picture])).toMatch(/^The pictures weren't added: .* Add them again/);
  expect(said([picture, { type: "application/pdf" }])).toMatch(/^The files weren't added/);
});

it("speaks of no connection only when there is none: one upload got no answer", () => {
  expect(said([picture], false)).toBe("The server didn't respond. Add it again.");
  expect(said([picture, picture], false)).toBe("The server didn't respond. Add them again.");
});

it("leaves what the server said as it is", () => {
  const full = new ApiError("unavailable", "The disk is full", 507);
  expect(notAdded(full, [picture], true)).toBe(full);
});
