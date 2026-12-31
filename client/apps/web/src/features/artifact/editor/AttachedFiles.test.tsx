import { ApiError } from "@cadenza/app-transport";
import { fireEvent, screen } from "@testing-library/react";
import { useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { AttachedFiles } from "./AttachedFiles.tsx";

afterEach(() => void vi.restoreAllMocks());

it.each([
  [true, /^The server didn't respond\. Add it again\.$/],
  [false, /^The file wasn't added: there was no connection to the server/],
])("says why a file wasn't added: online %s", async (online, why) => {
  vi.spyOn(navigator, "onLine", "get").mockReturnValue(online);
  const { services } = makeServices({});
  services.upload = () => Promise.reject(new ApiError("offline", "The server didn't answer, so this may have gone through.", 0));
  const onChange = vi.fn();
  renderWith(<AttachedFiles files={[]} onChange={onChange} />, services);
  const input = document.querySelector("input[type=file]")!;
  fireEvent.change(input, { target: { files: [new File(["x"], "plan.pdf", { type: "application/pdf" })] } });
  expect((await screen.findByRole("alert")).textContent).toMatch(why);
  expect(onChange).not.toHaveBeenCalled();
});

it("attaches the first files that fit beside those there, and names the others", async () => {
  const { services } = makeServices({});
  const sent: string[] = [];
  services.upload = (files) => {
    sent.push(...files.map((f) => f.name));
    return Promise.resolve(files.map((f) => ({ sha256: f.name, size: 1, type: f.type, name: f.name })));
  };
  const there = Array.from({ length: 15 }, (_, i) => ({ sha256: `old${i}`, size: 1, type: "image/png", name: `old${i}.png` }));
  const onChange = vi.fn<(files: { name: string }[]) => void>();
  renderWith(<AttachedFiles files={there} onChange={onChange} />, services);
  const files = Array.from({ length: 10 }, (_, i) => new File(["x"], `${i + 1}.png`, { type: "image/png" }));
  fireEvent.change(document.querySelector("input[type=file]")!, { target: { files } });
  expect((await screen.findByRole("alert")).textContent).toBe(
    "6.png, 7.png, 8.png, 9.png and 10.png weren't added: you can attach up to 20 files.",
  );
  expect(sent).toEqual(["1.png", "2.png", "3.png", "4.png", "5.png"]);
  expect(onChange.mock.calls[0]?.[0].map((f) => f.name)).toEqual([...there.map((f) => f.name), ...sent]);
});

it.each([
  { press: [0], left: ["p1-2.png"] },
  { press: [1], left: ["p1.png"] },
  { press: [0, 0], left: [] },
])("removes only the pressed one of two files with the same contents: $press", ({ press, left }) => {
  const { services } = makeServices({});
  const both = ["p1.png", "p1-2.png"].map((name) => ({ sha256: "same", size: 1, type: "image/png", name }));
  let now = both;
  const Canvas = () => {
    const [files, setFiles] = useState(both);
    now = files;
    return <AttachedFiles files={files} onChange={setFiles} />;
  };
  renderWith(<Canvas />, services);
  for (const at of press) fireEvent.click(screen.getAllByRole("button", { name: "Remove" })[at]!);
  expect(now.map((f) => f.name)).toEqual(left);
  expect(screen.queryAllByRole("listitem").map((li) => li.querySelector("b")?.textContent)).toEqual(left);
});
