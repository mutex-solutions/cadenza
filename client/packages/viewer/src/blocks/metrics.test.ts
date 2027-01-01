import { expect, it } from "vitest";
import { ctx } from "../test/setup.ts";
import { metrics } from "./metrics.ts";

const change = (value: unknown, before: unknown, more = {}) =>
  metrics(ctx(), [{ label: "n", value, before, ...more }]).querySelector(".cz-delta")?.textContent;

it.each<[value: unknown, before: unknown, change: string]>([
  [120, 100, "+20%"],
  [100, 120, "−17%"],
  [100, 100, "0.0%"],
  [1.2, 2.4, "−50%"],
  [-50, -100, "+50%"],
  [120, "100", "+20%"],
  [1250.5, "2.501,00", "−50%"],
  ["500,00", 1000.5, "−50%"],
  // The unit after or before the number, with a space of any width or none.
  ["3.1%", "3.8%", "−18%"],
  ["812 KB", "406 KB", "+100%"],
  ["812\u00a0KB", "406 KB", "+100%"],
  ["812KB", "406\u2009KB", "+100%"],
  ["$1,200.50", "$600.25", "+100%"],
  ["₫412M", "₫206M", "+100%"],
  ["US$ 12", "US$ 10", "+20%"],
  [" 12 ", "10", "+20%"],
  ["12 req/s", "10 req/s", "+20%"],
  // Thousands and fractions, where they can be told apart.
  ["500,00 €", "1.000,00 €", "−50%"],
  ["1,234,567", "1,000,000", "+23%"],
  ["1.234.567", "1.000.000", "+23%"],
  ["1 200", "1 000", "+20%"],
  ["1\u202f200,5", "1 000,5", "+20%"],
  ["1'200", "1'000", "+20%"],
  ["1’200.50", "1'000.50", "+20%"],
  ["1,200", "1,000.50", "+20%"],
  ["1.200", "1.000,50", "+20%"],
  ["1.250", "2.5", "−50%"],
  // The same whether it stands between thousands or before a fraction.
  ["$1,200", "$1,000", "+20%"],
  ["1.200 €", "1.000 €", "+20%"],
  ["USD 5", "USD 4", "+25%"],
  ["USD 1,200", "USD\u00a01,000", "+20%"],
  ["0.125", "0.250", "−50%"],
  ["12,5", "10,0", "+25%"],
  // Signs.
  ["-50", "-100", "+50%"],
  ["−50 ms", "-100 ms", "+50%"],
  ["+12", "10", "+20%"],
  ["-$5", "-$10", "+50%"],
])("%j after %j is a change of %s", (value, before, said) => {
  expect(change(value, before)).toBe(said);
});

it.each<[why: string, value: unknown, before: unknown]>([
  ["zero before", 5, 0],
  ["zero before, as text", "5", "0"],
  ["leading zeros", "007", "006"],
  ["leading zeros and a fraction", "007.5", "006.5"],
  ["times", "09:30", "10:00"],
  ["times without a zero", "9:30", "10:00"],
  ["hours of the day", "9 am", "10 am"],
  ["hours and minutes", "2h 30m", "1h 10m"],
  ["dates", "2024-01-02", "2024-06-01"],
  ["dates with dots", "02.01.2024", "01.06.2023"],
  ["dates with slashes", "1/2/2024", "6/1/2023"],
  ["days of a month", "12 March", "10 March"],
  ["versions", "1.2.3", "1.1.0"],
  ["versions with a letter", "v2.1", "v1.9"],
  ["addresses", "10.0.0.2", "10.0.0.1"],
  ["codes", "Q3", "Q2"],
  ["codes of three letters", "ACT 3", "ACT 2"],
  ["days after a month", "JAN 5", "JAN 3"],
  ["two currencies", "USD 5", "EUR 4"],
  ["amounts with two signs", "$1,200", "$1.000"],
  ["an amount that can be read two ways beside a whole one", "$1,200", "$950"],
  ["places in a row", "4th", "5th"],
  ["ranges", "10-20", "5-10"],
  ["shares", "3/4", "2/4"],
  ["brackets", "(500)", "(400)"],
  ["words", "many", "few"],
  ["another unit", "1 MB", "500 KB"],
  ["a unit on one side", "500 ms", "400"],
  ["the unit on another side", "€5", "4 €"],
  ["a percentage and a number", "5%", 4],
  ["thousands or a fraction, with a dot", "1.200", "1.000"],
  ["thousands or a fraction, with a comma", "1,200", "1,000"],
  ["thousands or a fraction beside a whole number", "1.200", "950"],
  ["thousands or a fraction beside a space between thousands", "1.200", "1 000"],
  ["two ways to write a fraction", "500,50", "400.50"],
  ["two ways to write thousands", "1 200", "1'000"],
  ["groups that are none", "12,34,567", "12,34,000"],
  ["two signs", "--5", "--4"],
  ["nothing", "", ""],
  ["yes or no", true, false],
])("says no percentage for %s", (_, value, before) => {
  expect(change(value, before)).toBeUndefined();
  expect(metrics(ctx(), [{ label: "n", value: 2, before: 1, good: "up" }]).querySelector(".cz-good")).not.toBeNull();
  expect(metrics(ctx(), [{ label: "n", value, before, good: "up" }]).querySelector(".cz-good, .cz-bad")).toBeNull();
});

it("a change that is given stands as it was written", () => {
  expect(change("007", "006", { delta: "+1" })).toBe("+1");
});
