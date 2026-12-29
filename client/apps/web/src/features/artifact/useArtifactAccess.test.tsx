import { act, fireEvent, screen } from "@testing-library/react";
import { useState } from "react";
import { expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { useArtifactAccess } from "./useArtifactAccess.ts";

function Page() {
  const [open, setOpen] = useState(false);
  const { access, named } = useArtifactAccess("t1", "owner", open);
  return (
    <>
      {access && <button onClick={() => setOpen(true)}>Agents see the title</button>}
      {open && named && <p>Agent access</p>}
    </>
  );
}

it("keeps what it knows while the names for the dialog are on their way, and says when they are there", async () => {
  let answer = () => {};
  const { services } = makeServices({
    "GET /api/v1/artifacts/t1/access": () => ({ body: { artifact_id: "t1", rule: "follow", hidden: false, grants: [], readers: 0 } }),
    "GET /api/v1/access": () => ({ body: { level: 1 } }),
    "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
    "GET /api/v1/machines": () => new Promise((go) => (answer = () => go({ body: { machines: [] } }))),
    "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
  });
  renderWith(<Page />, services);
  const line = await screen.findByRole("button");
  line.focus();
  fireEvent.click(line);
  await act(async () => {});
  expect(document.activeElement).toBe(line);
  expect(screen.queryByText("Agent access")).toBeNull();
  await act(async () => answer());
  expect(await screen.findByText("Agent access")).toBeTruthy();
  expect(document.activeElement).toBe(line);
});
