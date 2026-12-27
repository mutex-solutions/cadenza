// A save whose answer was lost is sent again: it is the same save for the server, and never somebody else's version.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it } from "vitest";
import type { PostView } from "@cadenza/app-transport/api";
import { editPage, entry, post } from "./test/forms.tsx";

beforeEach(() => localStorage.clear());
interface Body {
  save_id: string;
  base_version: number;
  add?: { at: number; data: { day: string } };
  data?: { summary: string };
}
const text = (value: string) => ({ name: "summary", label: "Summary", block: "text", value: { md: value, html: value } });
const day = (name: string, value: string) => ({
  name,
  label: "Day",
  block: "webpage",
  added: true,
  value: { file: { sha256: value, size: 1, type: "text/html", name, block: { name: "day", version: 1, data: { day: value } } } },
});

/** A server that knows its own saves again (page_save.go), and loses its first answer. */
function server() {
  const posts: PostView[] = [post("plan", [text("One")])];
  const ids: (string | undefined)[] = [undefined];
  const bodies: Body[] = [];
  const routes = {
    "GET /api/v1/catalog": () => ({ body: { recent: [], items: [entry("block", "day", "agent")] } }),
    "GET /api/v1/catalog/block/day": () => ({
      body: {
        entry: entry("block", "day", "agent"),
        definition: { fields: [{ name: "day", type: "text", required: true }] },
        versions: [],
      },
    }),
    "GET /api/v1/threads/t1": () => ({ body: { thread: { id: "t1" }, posts, questions: [], replies: [] } }),
    "POST /api/v1/artifacts/t1/page": (call: { body: unknown }) => {
      const b = call.body as Body;
      bodies.push(b);
      const since = ids.slice(b.base_version);
      if (since.some((id) => id !== b.save_id))
        return { status: 409, body: { error: { kind: "conflict", message: "a newer version is ready" } } };
      const slots = [...(posts[b.base_version - 1]!.attachments[0]!.data as { slots: object[] }).slots];
      if (b.add) slots.splice(b.add.at, 0, day("added_1", b.add.data.day));
      else slots[0] = text(b.data!.summary);
      const next = post("plan", slots, posts.length + 1);
      if (JSON.stringify(next.attachments) !== JSON.stringify(posts.at(-1)!.attachments)) {
        posts.push(next);
        ids.push(b.save_id);
      }
      if (bodies.length === 1) return Promise.reject(new TypeError("Failed to fetch"));
      return { body: { artifact_id: "t1", post_id: "p", version: posts.length } };
    },
  };
  const shown = () => (posts.at(-1)!.attachments[0]!.data as { slots: { value: { md?: string; file?: { sha256: string } } }[] }).slots;
  return { routes, bodies, posts, page: () => shown().map((s) => s.value.md ?? s.value.file?.sha256) };
}
type Server = ReturnType<typeof server>;
const save = () => fireEvent.click(screen.getByText("Save version"));
const lost = () => screen.findByText(/may have gone through|Can't reach/);
const closed = () => waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

async function add(s: Server) {
  const shown = editPage(s.posts.at(-1)!, s.routes);
  fireEvent.click((await screen.findAllByLabelText("Add a block here", {}, { timeout: 3000 }))[1]!);
  fireEvent.click(await screen.findByRole("button", { name: /Day/ }));
  return { ...shown, field: await screen.findByRole<HTMLInputElement>("textbox", { name: "Day" }) };
}
async function correct(s: Server) {
  const shown = editPage(s.posts.at(-1)!, s.routes);
  fireEvent.click(await screen.findByRole("button", { name: "Edit Summary" }, { timeout: 3000 }));
  return { ...shown, field: await screen.findByRole<HTMLTextAreaElement>("textbox", { name: "Summary" }) };
}
const type = (el: Element, value: string) => fireEvent.change(el, { target: { value } });

it.each([
  ["adding", add, ["One", "Two"], ["One", "Three"]],
  ["correcting", correct, ["Two"], ["Three"]],
] as const)("%s: sends the same save again, asks nothing and leaves one", async (_, open, two, three) => {
  const s = server();
  const { field, unmount } = await open(s);
  type(field, "Two");
  save();
  await lost();
  save();
  await closed();
  expect(s.bodies[1]).toEqual(s.bodies[0]);
  expect(s.page()).toEqual(two);
  unmount();

  // The same with other words in between, after the page was loaded again.
  const t = server();
  const first = await open(t);
  type(first.field, "Two");
  save();
  await lost();
  first.unmount();
  const second = await open(t);
  expect(second.field.value).toBe("Two");
  type(second.field, "Three");
  save();
  await closed();
  expect(t.page()).toEqual(three);
  expect(t.bodies[1]!.save_id).toBe(t.bodies[0]!.save_id);
});
