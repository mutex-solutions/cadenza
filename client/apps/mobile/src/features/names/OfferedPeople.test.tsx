import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { StyleSheet } from "react-native";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient } from "../../test/artifact";
import { OfferedPeople } from "./OfferedPeople";

const MAI = { id: "o1", handle: "mai.tran", name: "Mai Tran", known: true };
const PHAM = { id: "o2", handle: "mai.pham", name: "Mai Pham", known: true, was: "maip", was_until: Date.parse("2027-03-02T12:00:00Z") };

async function show(find: (q: string) => unknown, over: Partial<Parameters<typeof OfferedPeople>[0]> = {}) {
  const client = fakeClient({ "people-find": (o) => find((o as { query: { q: string } }).query.q) });
  const onPick = jest.fn();
  const ui = (typed: string | undefined) => <OfferedPeople client={client} typed={typed} onPick={onPick} {...over} />;
  const view = await render(ui(undefined));
  const type = async (typed: string | undefined) => {
    await view.rerender(ui(typed));
    await act(async () => void (await jest.advanceTimersByTimeAsync(300)));
  };
  return { client, onPick, type };
}

describe("OfferedPeople", () => {
  beforeEach(() => void jest.useFakeTimers({ now: Date.parse("2026-12-26T12:00:00Z") }));
  afterEach(() => void jest.useRealTimers());

  it("shows the first and last initials beside the full name", async () => {
    const s = await show(() => ({ people: [{ ...MAI, name: "Nguyễn Thị Mai" }] }));
    await s.type("mai");
    expect(screen.getByText("NM")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Nguyễn Thị Mai, @mai.tran" })).toBeTruthy();
  });

  it("offers nobody before the field is used, then whom the server says, with the name they had", async () => {
    const s = await show(() => ({ people: [MAI, PHAM] }), { known: true });
    expect(s.client.call).not.toHaveBeenCalled();
    await s.type("");
    expect(screen.getByRole("button", { name: "Mai Tran, @mai.tran" })).toBeTruthy();
    expect(screen.getByText("@mai.pham · was @maip until 2 March")).toBeTruthy();
    expect(screen.getByText(/^For anyone else, type their full @name/)).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: /^Mai Pham/ }));
    expect(s.onPick).toHaveBeenCalledWith("@mai.pham");
  });

  it("keeps a long display name on one line, and shows the @name as the name of somebody without one", async () => {
    const long = { id: "o3", handle: "le.thi.huong", name: "Lê Thị Hương with a display name that goes on and on" };
    await (await show(() => ({ people: [long, { id: "o4", handle: "pham.hong.nhung", name: "" }] }))).type("h");
    const name = screen.getByText(long.name);
    expect(name).toHaveProp("numberOfLines", 1);
    const only = screen.getByText("@pham.hong.nhung");
    expect(only).toHaveStyle(StyleSheet.flatten(name.props.style as object));
    expect(only.props.numberOfLines).toBeUndefined();
  });

  it("has its note under the list, not as one more row of it", async () => {
    await (await show(() => ({ people: [MAI] }), { known: true })).type("m");
    expect(screen.getByText(/^For anyone else/).parent).toBe(screen.getByTestId("offered-people"));
    expect(screen.getByRole("button", { name: /^Mai Tran/ }).parent).not.toBe(screen.getByTestId("offered-people"));
  });

  it.each(["@mai.tran", "@Mai.Tran"])("doesn't offer %s when already chosen", async (chosen) => {
    const s = await show(() => ({ people: [MAI, PHAM] }), { chosen: [chosen] });
    await s.type("mai");
    expect(screen.queryByRole("button", { name: /^Mai Tran/ })).toBeNull();
    expect(screen.getByRole("button", { name: /^Mai Pham/ })).toBeTruthy();
  });

  it("closes once somebody is chosen or what was typed became a person, also for an answer on its way", async () => {
    const client = fakeClient({ "people-find": () => ({ people: [MAI, PHAM] }) });
    const ui = (typed: string, chosen: string[]) => <OfferedPeople client={client} typed={typed} chosen={chosen} onPick={jest.fn()} />;
    const rest = () => act(async () => void (await jest.advanceTimersByTimeAsync(300)));
    const view = await render(ui("mai", []));
    await rest();
    expect(screen.getAllByRole("button")).toHaveLength(2);
    await view.rerender(ui("", ["mai@x.com"]));
    expect(screen.queryByTestId("offered-people")).toBeNull();
    await rest();
    expect(screen.queryByTestId("offered-people")).toBeNull();
    await view.rerender(ui("mai", ["mai@x.com"]));
    await rest();
    await fireEvent.press(screen.getByRole("button", { name: /^Mai Pham/ }));
    expect(screen.queryByTestId("offered-people")).toBeNull();
  });

  it("asks for the name put back into the field", async () => {
    const finds: string[] = [];
    const client = fakeClient({ "people-find": (o) => (finds.push((o as { query: { q: string } }).query.q), { people: [MAI, PHAM] }) });
    const ui = (typed: string, chosen: string[]) => <OfferedPeople client={client} typed={typed} chosen={chosen} onPick={jest.fn()} />;
    const view = await render(ui("", ["@mai"]));
    await view.rerender(ui("@mai", []));
    await act(async () => void (await jest.advanceTimersByTimeAsync(300)));
    expect(finds).toEqual(["mai"]);
  });

  it("says where people are when there is more than one server", async () => {
    const s = await show(() => ({ people: [MAI] }), { server: "Work" });
    await s.type("ma");
    expect(screen.getByText("@mai.tran on Work")).toBeTruthy();
    expect(screen.queryByText(/^For anyone else/)).toBeNull();
  });

  it("shows no more than fit above the keyboard", async () => {
    const s = await show(() => ({ people: Array.from({ length: 20 }, (_, i) => ({ id: `o${i}`, handle: `mai.${i}`, name: `Mai ${i}` })) }));
    await s.type("mai");
    expect(screen.getAllByRole("button")).toHaveLength(5);
  });

  it("keeps offering who fits while the server takes no more questions, and asks again after its wait", async () => {
    let full = false;
    const s = await show(() => {
      if (full) throw new ApiError("rate_limited", "too many attempts", 429, undefined, undefined, { retryAfter: 40 });
      return { people: [MAI, PHAM] };
    });
    await s.type("");
    full = true;
    await s.type("mai p");
    expect(screen.getAllByRole("button")).toHaveLength(1);
    expect(screen.getByRole("button", { name: /^Mai Pham/ })).toBeTruthy();
    await s.type("mai");
    expect(screen.getAllByRole("button")).toHaveLength(2);
    expect(s.client.call).toHaveBeenCalledTimes(2);
    full = false;
    await act(async () => void (await jest.advanceTimersByTimeAsync(40_000)));
    expect(s.client.call).toHaveBeenCalledTimes(3);
    expect(screen.getAllByRole("button")).toHaveLength(2);
  });

  it("offers nobody on a server without the list, and doesn't ask it again", async () => {
    const s = await show(() => {
      throw new ApiError("not_found", "no such route", 404);
    });
    await s.type("ma");
    await s.type("mai");
    expect(screen.queryByTestId("offered-people")).toBeNull();
    expect(s.client.call).toHaveBeenCalledTimes(1);
  });
});
