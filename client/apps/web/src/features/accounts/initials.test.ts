import { expect, it } from "vitest";
import { initials } from "@cadenza/app-state";

it("uses the first and last words of a name", () => {
  expect(initials("Nguyễn Thị Lan")).toBe("NL");
  expect(initials("Đức")).toBe("Đ");
  expect(initials("alex.le@acme.dev")).toBe("AL");
});
