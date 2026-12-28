/** The line before a first share, in the three places that make a kept name live. */
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import type { PublishRequest } from "@cadenza/app-transport/api";
import { makeServices, renderWith, type Routes } from "../../app/test/helpers.tsx";
import { PublishRequestCards } from "../artifact/cards/PublishRequestCards.tsx";
import { host, sent, shared } from "../sharing/fixtures.ts";
import { PublishRequests } from "../sharing/PublishRequests.tsx";
import { RequestRow } from "../sharing/RequestRow.tsx";
import { SendSection } from "../sharing/SendSection.tsx";
import { settle } from "../sharing/useSettled.ts";
import { own } from "@cadenza/app-state/test/names";
import { notFree, oldOwn } from "./fixtures.ts";

const here = { name: "Home", url: "http://c.test" };
const SEND = "/api/v1/artifacts/t_1/send";

function send(routes: Routes, hosts = [] as ReturnType<typeof host>[], mode?: string) {
  const s = makeServices({ [`POST ${SEND}`]: () => ({ body: sent({ audience: "person" }) }), ...routes });
  const done = vi.fn();
  renderWith(<SendSection id="t_1" here={{ ...here, mode }} data={{ hosts, copies: [] }} onDone={done} />, s.services);
  const to = screen.getByLabelText("Email or @name");
  fireEvent.change(to, { target: { value: "@thu.le" } });
  return {
    ...s,
    done,
    press: () => fireEvent.click(screen.getByRole("button", { name: "Send" })),
    /** What was sent, without the number each send has of its own. */
    bodies: () => s.f.of("POST", SEND).map((c) => ({ ...(c.body as object), send_id: undefined })),
  };
}
/** The line's text, or null. */
const line = () => document.querySelector(".seen-as p")?.textContent ?? null;

it("says before the first send how others will see you, sends that name, and is gone after", async () => {
  const { press, bodies, done } = send({ "GET /api/v1/people": () => ({ body: own() }) });
  await waitFor(() => expect(line()).toBe("They will see you as @mai.tran on c.test Change"));
  press();
  await waitFor(() => expect(done).toHaveBeenCalled());
  expect(bodies()).toEqual([{ to: "@thu.le", as: "mai.tran" }]);
  expect(line()).toBeNull();
});

it("changes the name in place, and a name that is not free keeps the person and sends nothing", async () => {
  let free = false;
  const { press, bodies } = send({
    "GET /api/v1/people": () => ({ body: own() }),
    [`POST ${SEND}`]: () => (free ? { body: sent({ audience: "person" }) } : notFree("mai", "mai.47")),
  });
  fireEvent.click(await screen.findByRole("button", { name: "Change your @name" }));
  const field = screen.getByLabelText("They will see you as") as HTMLInputElement;
  expect([field.value, document.activeElement]).toEqual(["mai.tran", field]);
  fireEvent.change(field, { target: { value: "mai" } });
  press();
  expect(await screen.findByText("@mai isn't available.")).toBeTruthy();
  expect(screen.getByRole("list", { name: "People added" }).textContent).toBe("@thu.le");
  free = true;
  fireEvent.click(screen.getByRole("button", { name: "@mai.47" }));
  press();
  await waitFor(() => expect(bodies()).toHaveLength(2));
  expect(bodies()).toEqual([
    { to: "@thu.le", as: "mai" },
    { to: "@thu.le", as: "mai.47" },
  ]);
});

it("doesn't send at a press that came before the line was there", async () => {
  let answer: (r: object) => void = () => undefined;
  const { press, bodies, done, f } = send({ "GET /api/v1/people": () => new Promise((r) => (answer = r)) });
  await waitFor(() => expect(f.of("GET", "/api/v1/people")).toHaveLength(1));
  press();
  answer({ body: own() });
  expect(await screen.findByText(/^Check the name others will see/)).toBeTruthy();
  expect(bodies()).toEqual([]);
  press();
  await waitFor(() => expect(done).toHaveBeenCalled());
});

it.each([
  ["a live name", own({ handle: "mai", suggested: undefined }), { to: "@thu.le", as: "mai" }],
  ["an older server", oldOwn("mai"), { to: "@thu.le" }],
])("shows no line for %s", async (_, people, body) => {
  const { press, bodies, done } = send({ "GET /api/v1/people": () => ({ body: people }) });
  press();
  await waitFor(() => expect(done).toHaveBeenCalled());
  expect(bodies()).toEqual([body]);
  expect(line()).toBeNull();
});

it("sends nothing, and says why, while the name can't be read", async () => {
  const { press, bodies } = send({
    "GET /api/v1/people": () => ({ status: 500, body: { error: { kind: "internal", message: "the server is in trouble" } } }),
  });
  press();
  const list = await screen.findByRole("list", { name: "People added" });
  await waitFor(() => expect(list.textContent).toMatch(/the server is in trouble/i));
  expect(bodies()).toEqual([]);
});

it("on Local, shows the name on the source it goes through and sends it there", async () => {
  const { press, bodies, done } = send(
    {
      "GET /api/v1/people": () => ({ body: oldOwn() }),
      "GET /api/v1/share-hosts/h1/handle": () => ({ body: { suggested: "long.dinh", suggested_from: "email", server: "mutex.test" } }),
    },
    [host()],
    "local",
  );
  await waitFor(() => expect(line()).toBe("They will see you as @long.dinh on mutex.test Change"));
  press();
  await waitFor(() => expect(done).toHaveBeenCalled());
  expect(bodies()).toEqual([{ to: "@thu.le", host_id: "h1", as: "long.dinh" }]);
});

it("shows no line for a source that is older", async () => {
  const { press, bodies, done, f } = send(
    { "GET /api/v1/share-hosts/h1/handle": () => ({ body: { server: "mutex.test" } }) },
    [host()],
    "local",
  );
  await waitFor(() => expect(f.of("GET", "/api/v1/share-hosts/h1/handle")).toHaveLength(1));
  press();
  await waitFor(() => expect(done).toHaveBeenCalled());
  expect([line(), bodies()]).toEqual([null, [{ to: "@thu.le", host_id: "h1" }]]);
});

it("accepts under the name the card shows; declining makes nothing live", async () => {
  const answered = vi.fn();
  const { services, f } = makeServices({
    "GET /api/v1/people": () => ({ body: own() }),
    "POST /api/v1/shared/c1/decide": () => ({ body: shared({ state: "accepted" }) }),
  });
  renderWith(<RequestRow item={shared()} onAnswered={answered} />, services);
  await waitFor(() => expect(line()).toBe("The others there will see you as @mai.tran Change"));
  const accept = screen.getByRole("button", { name: "Accept once" });
  // Read before the button that acts on it.
  expect(document.querySelector(".seen-as")!.compareDocumentPosition(accept) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Decline" }));
  await waitFor(() => expect(answered).toHaveBeenCalledTimes(1));
  expect(line()).not.toBeNull();
  fireEvent.click(accept);
  await waitFor(() => expect(answered).toHaveBeenCalledTimes(2));
  expect(f.of("POST", "/api/v1/shared/c1/decide").map((c) => c.body)).toEqual([
    { decision: "decline" },
    { decision: "once", as: "mai.tran" },
  ]);
});

const ask: PublishRequest = {
  id: "pr1",
  artifact_id: "t_1",
  title: "Checkout plan",
  session_id: "s",
  machine_id: "m",
  agent: "codex",
  dest: "person",
  to: "@mai",
  version: 3,
  status: "open",
  created_at: 0,
};

it.each([
  ["in Settings", () => <PublishRequests />],
  ["on the artifact", () => <PublishRequestCards artifactId="t_1" notify={{ done: vi.fn() } as never} />],
])("allows an agent's send under the name the card shows, %s", async (_, card) => {
  let decided = false;
  const { services, f } = makeServices({
    "GET /api/v1/people": () => ({ body: own({ suggested: "long.dinh" }) }),
    "GET /api/v1/publish-requests": () => ({ body: { requests: decided ? [] : [ask] } }),
    "POST /api/v1/publish-requests/pr1/decide": () => {
      decided = true;
      return { body: {} };
    },
  });
  renderWith(card(), services);
  await waitFor(() => expect(line()).toBe("It goes out as @long.dinh Change"));
  const allow = screen.getByRole("button", { name: /^Allow sending/ }) as HTMLButtonElement;
  await waitFor(() => expect(allow.disabled).toBe(false));
  fireEvent.click(allow);
  await waitFor(() =>
    expect(f.of("POST", "/api/v1/publish-requests/pr1/decide")[0]?.body).toEqual({ decision: "allow", version: 3, as: "long.dinh" }),
  );
  await waitFor(() => expect(line()).toBeNull());
});

it("has no line on an agent's request to publish a page: no name goes out with it", async () => {
  const { services, f } = makeServices({
    "GET /api/v1/people": () => ({ body: own() }),
    "GET /api/v1/publish-requests": () => ({ body: { requests: [{ ...ask, dest: "host", host: "Mutex", to: undefined }] } }),
  });
  renderWith(<PublishRequests />, services);
  expect(await screen.findByRole("button", { name: "Allow publishing" })).toBeTruthy();
  expect(f.of("GET", "/api/v1/people")).toHaveLength(0);
});

it("keeps the source while a send is on its way, and the next one goes under the name on its own source", async () => {
  let answer: (r: object) => void = () => undefined;
  const { press, bodies, done } = send(
    {
      "GET /api/v1/people": () => ({ body: own() }),
      "GET /api/v1/share-hosts/h1/handle": () => ({ body: { suggested: "beth", server: "mutex.test" } }),
      [`POST ${SEND}`]: () => new Promise((r) => (answer = r)),
    },
    [host()],
  );
  await screen.findByText("@mai.tran");
  press();
  await waitFor(() => expect(bodies()).toHaveLength(1));
  const via = screen.getByLabelText("Via") as HTMLSelectElement;
  expect(via.disabled).toBe(true);
  answer({ body: sent({ audience: "person" }) });
  await waitFor(() => expect(done).toHaveBeenCalled());
  fireEvent.change(via, { target: { value: "h1" } });
  await screen.findByText("@beth");
  fireEvent.change(screen.getByLabelText("Email or @name"), { target: { value: "@alex" } });
  press();
  await waitFor(() => expect(bodies()).toHaveLength(2));
  expect(bodies()[1]).toEqual({ to: "@alex", host_id: "h1", as: "beth" });
});

it("holds Allow back again when the line comes late and moves the button", async () => {
  vi.useFakeTimers();
  try {
    let answer: (r: object) => void = () => undefined;
    const { services } = makeServices({
      "GET /api/v1/people": () => new Promise((r) => (answer = r)),
      "GET /api/v1/publish-requests": () => ({ body: { requests: [ask] } }),
    });
    renderWith(<PublishRequests />, services);
    const allow = () => (screen.getByRole("button", { name: "Allow sending" }) as HTMLButtonElement).disabled;
    const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
    await pass(1);
    await pass(settle.ms);
    expect(allow()).toBe(false);
    await act(async () => answer({ body: own() }));
    await pass(1);
    expect([line(), allow()]).toEqual(["It goes out as @mai.tran Change", true]);
    await pass(settle.ms);
    expect(allow()).toBe(false);
  } finally {
    vi.useRealTimers();
  }
});

it("holds Allow back again when the line says that your live name is another one", async () => {
  vi.useFakeTimers();
  try {
    let live = "first";
    const { services } = makeServices({
      "GET /api/v1/people": () => ({ body: own({ handle: live, suggested: undefined }) }),
      "GET /api/v1/publish-requests": () => ({ body: { requests: [ask] } }),
      [`POST /api/v1/publish-requests/${ask.id}/decide`]: () => {
        live = "second";
        return { status: 409, body: { error: { kind: "conflict", message: "x", reason: "handle_changed", free: [live] } } };
      },
    });
    renderWith(<PublishRequests />, services);
    const allow = () => screen.getByRole("button", { name: "Allow sending" }) as HTMLButtonElement;
    const pass = (ms: number) => act(() => vi.advanceTimersByTimeAsync(ms));
    await pass(1);
    await pass(settle.ms);
    expect(allow().disabled).toBe(false);
    fireEvent.click(allow());
    await pass(1);
    expect(screen.getByRole("alert").textContent).toBe("You're @second here now. Press again.");
    expect(allow().disabled).toBe(true);
    await pass(settle.ms);
    expect(allow().disabled).toBe(false);
  } finally {
    vi.useRealTimers();
  }
});

it("asks for a name when the one kept was made up, and sends nothing until there is one", async () => {
  const { press, bodies, done } = send({
    "GET /api/v1/people": () => ({ body: own({ email: "", suggested: "reader.8339", suggested_from: "nothing" }) }),
  });
  const field = (await screen.findByLabelText("They will see you as")) as HTMLInputElement;
  expect(field.value).toBe("");
  // Whoever types a person's address goes on typing there.
  expect(document.activeElement).not.toBe(field);
  expect(screen.getByText(/^Choose the @name people here see/)).toBeTruthy();
  expect(document.body.textContent).not.toContain("reader.8339");
  press();
  expect(await screen.findByText("Choose your @name, then press again.")).toBeTruthy();
  // Said once.
  expect(screen.queryByText(/^Choose the @name people here see/)).toBeNull();
  expect(bodies()).toEqual([]);
  fireEvent.change(field, { target: { value: "mai" } });
  press();
  await waitFor(() => expect(done).toHaveBeenCalled());
  expect(bodies()).toEqual([{ to: "@thu.le", as: "mai" }]);
});

it("says which server the name is for when it goes through another one, also while you type it", async () => {
  send(
    {
      "GET /api/v1/people": () => ({ body: oldOwn() }),
      "GET /api/v1/share-hosts/h1/handle": () => ({ body: { suggested: "reader.8339", suggested_from: "nothing", server: "mutex.test" } }),
    },
    [host()],
    "local",
  );
  const field = await screen.findByLabelText("They will see you as");
  expect(screen.getByText(/^Choose the @name people on mutex\.test see/)).toBeTruthy();
  fireEvent.change(field, { target: { value: "mai" } });
  expect(screen.getByText("@mai on mutex.test")).toBeTruthy();
});
