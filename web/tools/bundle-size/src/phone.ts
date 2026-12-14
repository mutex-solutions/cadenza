// The phone app's budgets: its JavaScript (Hermes bytecode) and the APK.
import type { Budgets } from "./budgets.ts";

const MB = 1024 * 1024;

/** Sizes of an Android release build, in bytes. */
export interface PhoneSizes {
  bundle: number;
  apk: number;
}

/** A line per size, and the failures. */
export function checkPhone(s: PhoneSizes, b: Budgets): { lines: string[]; failures: string[] } {
  const items = [
    { what: "JS bundle (Hermes bytecode)", size: s.bundle, limit: b.phone.hermesBundleMB * MB },
    { what: "APK", size: s.apk, limit: b.phone.apkMB * MB },
  ];
  const mb = (n: number) => `${(n / MB).toFixed(2)} MB`;
  return {
    lines: items.map((i) => `${i.what}: ${mb(i.size)} (budget ${mb(i.limit)})`),
    failures: items.filter((i) => i.size > i.limit).map((i) => `${i.what} is ${mb(i.size)}, over its ${mb(i.limit)} budget.`),
  };
}
