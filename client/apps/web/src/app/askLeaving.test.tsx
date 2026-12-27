// A screen with words that are nowhere else is not left by a link, a key or the browser's Back before it lets go.
import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it } from "vitest";
import { askLeaving, navigate, usePath } from "./router.tsx";

function Shown() {
  return <p>{usePath()}</p>;
}
const shown = () => screen.getByRole("paragraph").textContent;
const settled = () => act(() => new Promise((done) => setTimeout(done, 30)));

let answers: ((leave: boolean) => void)[] = [];
let stop = () => {};
const hold = () => (stop = askLeaving(() => new Promise((done) => answers.push(done))));
const answer = async (leave: boolean) => {
  answers.at(-1)?.(leave);
  await settled();
};
beforeEach(() => {
  answers = [];
  history.replaceState(null, "", "/");
  render(<Shown />);
  act(() => navigate("/a/t1"));
  act(() => navigate("/a/t1/edit"));
});
afterEach(() => stop());

it("stays at a link until it is let go", async () => {
  hold();
  act(() => navigate("/settings"));
  expect(shown()).toBe("/a/t1/edit");
  await answer(false);
  expect(shown()).toBe("/a/t1/edit");
  act(() => navigate("/settings"));
  await answer(true);
  expect(shown()).toBe("/settings");
});

it("stays at the browser's Back, with its address, and goes there once it is let go", async () => {
  hold();
  act(() => history.back());
  await settled();
  expect(answers).toHaveLength(1);
  expect(shown()).toBe("/a/t1/edit");
  expect(location.pathname).toBe("/a/t1/edit");
  await answer(false);
  act(() => history.back());
  await settled();
  await answer(true);
  expect(shown()).toBe("/a/t1");
  expect(location.pathname).toBe("/a/t1");
  // Let go once: the next screen is left as ever.
  stop();
  act(() => history.back());
  await settled();
  expect(shown()).toBe("/");
});

it("asks nobody for another query of the same screen, or when nothing would be lost", () => {
  hold();
  act(() => navigate("/a/t1/edit?do=share"));
  expect(answers).toHaveLength(0);
  stop();
  stop = askLeaving(() => undefined);
  act(() => navigate("/settings"));
  expect(shown()).toBe("/settings");
});
