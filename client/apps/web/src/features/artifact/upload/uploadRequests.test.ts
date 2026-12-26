import { expect, it, vi } from "vitest";
import { onUploadRequest, requestUpload } from "./uploadRequests.ts";

it("gives files chosen before the dialog's host was there to it, once", () => {
  const files = [new File(["a"], "plan.pdf")];
  requestUpload(files);
  const host = vi.fn();
  const stop = onUploadRequest(host);
  expect(host).toHaveBeenCalledExactlyOnceWith(files);
  stop();
  const next = vi.fn();
  onUploadRequest(next)();
  expect(next).not.toHaveBeenCalled();
});
