// Access and public links may answer out of order while the note is open.
import { expect, it } from "@jest/globals";
import { act, render, screen, waitFor } from "@testing-library/react-native";
import { createClient } from "@cadenza/app-transport";
import { source } from "../../test/noteSource";
import { NoteWho } from "./NoteWho";

it.each(["copies", "access"])("keeps the latest %s when an earlier answer arrives last", async (what) => {
  const s = source();
  let release!: () => void;
  const wait = new Promise<void>((resolve) => (release = resolve));
  let held = false;
  const client = createClient({
    fetch: async (url, init) => {
      if (!held && String(url).endsWith(`/artifacts/t1/${what}`)) {
        held = true;
        await wait;
        return new Response(JSON.stringify(what === "copies" ? { copies: [] } : { hidden: true, readers: 0 }));
      }
      return s.server.fetch(url, init);
    },
  });
  await render(
    <NoteWho
      opening={false}
      people={{ count: 1 }}
      place={{ ...s.place, client }}
      artifactId="t1"
      onOpen={() => undefined}
      onAgents={() => undefined}
    />,
  );
  await waitFor(() => expect(held).toBe(true));
  if (what === "copies") s.says.copies = [{ id: "c1", audience: "public", state: "live", sync: "manual" }];
  await s.tell("t1");
  const line = what === "copies" ? "Published" : "All your agents can read this";
  await waitFor(() => expect(screen.getByTestId("note-who")).toHaveTextContent(line));
  await act(async () => release());
  expect(screen.getByTestId("note-who")).toHaveTextContent(line);
});

it("updates both access lines on a source-wide change of level", async () => {
  const s = source();
  let menu: string | undefined;
  await render(
    <NoteWho
      opening={false}
      people={{ count: 1 }}
      place={s.place}
      artifactId="t1"
      onOpen={() => undefined}
      onAgents={(value) => {
        menu = value;
      }}
    />,
  );
  await waitFor(() => expect(menu).toBe("All your agents can read this"));
  s.says.access = { ...s.says.access, rule: "follow", readers: 0 };
  await s.levelChanged();
  expect(menu).toBe("Agents see the title");
  expect(screen.getByTestId("note-who")).toHaveTextContent(menu!);
});

it("says at once that an unpublished note is hidden from agents, and what holds when it is published again", async () => {
  const s = source();
  await render(
    <NoteWho opening={false} people={{ count: 1 }} place={s.place} artifactId="t1" onOpen={() => undefined} onAgents={() => undefined} />,
  );
  const line = () => screen.getByTestId("note-who");
  await waitFor(() => expect(line()).toHaveTextContent("All your agents can read this"));
  for (const [unpublished, says] of [
    [true, "Hidden from agents"],
    [false, "All your agents can read this"],
  ] as const) {
    s.says.access = { ...s.says.access, unpublished };
    await s.tell("t1");
    await waitFor(() => expect(line()).toHaveTextContent(says));
  }
});
