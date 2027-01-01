/** How much a key number changed, where that can be told: from two plain numbers of one unit, written the same way. */
import { isExact, written } from "@cadenza/app-transport";

/** What stands after a number that counts nothing: the time of a day, a place in a row, a day of a month. */
const NO_UNIT =
  /^(?:[ap]\.?m\.?|st|nd|rd|th|jan(uary)?|feb(ruary)?|mar(ch)?|apr(il)?|may|june?|july?|aug(ust)?|sept?(ember)?|oct(ober)?|nov(ember)?|dec(ember)?)\.?$/i;

interface Amount {
  /** It came as a number. */
  n?: number;
  sign: number;
  digits: string;
  unit: string;
  /** What stands between thousands, and before the fraction. */
  group?: string;
  point?: string;
  /** "." or "," with three digits after it: one or the other. */
  either?: string;
}

function amountOf(v: unknown): Amount | undefined {
  if (typeof v === "number" || isExact(v)) return { n: Number(written(v)), sign: 1, digits: "", unit: "|" };
  if (typeof v !== "string") return undefined;
  // A sign, a currency, a sign after it, the number, and a unit without digits.
  const amountWithUnit =
    /^([-+−]?)\s?((?:USD|EUR|GBP|JPY|CNY|CHF|CAD|AUD|SGD|INR|VND|\p{L}{0,3}\p{Sc})?)\s?([-+−]?)(\d(?:[\d.,'’\s]*\d)?)\s?((?:[%‰°\p{L}\p{Sc}]\D*)?)$/u;
  const [, sign, currency, inner, digits = "", unit = ""] = amountWithUnit.exec(v.trim()) ?? [];
  if (!digits || (sign && inner) || NO_UNIT.test(unit)) return undefined;
  const amount = { sign: /[-−]/.test(`${sign}${inner}`) ? -1 : 1, digits, unit: `${currency}|${unit.replace(/\s/g, " ")}` };
  if (/^(0|[1-9]\d*)$/.test(digits)) return amount;
  const [, whole = "", mark, rest = ""] = /^(0|[1-9]\d*)([.,])(\d+)$/.exec(digits) ?? [];
  if (mark) return { ...amount, [/^[1-9]\d{0,2}$/.test(whole) && rest.length === 3 ? "either" : "point"]: mark };
  const [, group, point] = /^[1-9]\d{0,2}([.,'’\s])\d{3}(?:\1\d{3})*(?:([.,])\d+)?$/.exec(digits) ?? [];
  if (!group || group === point) return undefined;
  const other = { ".": ",", ",": "." }[group];
  return { ...amount, group: group === "’" ? "'" : group.replace(/\s/, " "), point: point ?? other };
}

/** The number, once it is known what stands before a fraction. */
function size({ n, sign, digits, either }: Amount, point: string | undefined): number {
  if (n !== undefined) return n;
  const whole = either && either !== point ? digits.replace(either, "") : digits;
  const plain = point
    ? whole
        .split(point)
        .map((part) => part.replace(/[.,'’\s]/g, ""))
        .join(".")
    : whole.replace(/['’\s]/g, "");
  return sign * Number(plain);
}

/** In percent of the number before; undefined where it can't be told, or that was zero. */
export function changeInPercent(value: unknown, before: unknown): number | undefined {
  const [now, was] = [amountOf(value), amountOf(before)];
  if (!now || !was || now.unit !== was.unit) return undefined;
  const point = now.point ?? was.point;
  // "$1,200" after "$1,000": the same whether it stands between thousands or before a fraction. Without a unit it may count nothing.
  const same = now.unit !== "|" && now.either === was.either;
  for (const a of [now, was]) {
    if (a.point && a.point !== point) return undefined;
    if (a.either && !point && !same) return undefined;
    if (a.either && a.either !== point) a.group = a.either;
  }
  if (now.group && was.group && now.group !== was.group) return undefined;
  const [n, from] = [size(now, point), size(was, point)];
  return from ? ((n - from) / Math.abs(from)) * 100 : undefined;
}
