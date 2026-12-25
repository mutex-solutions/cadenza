import { randomUUID } from "node:crypto";
import type { Page } from "@playwright/test";
import type { App } from "./app.ts";
import type { SessionKey } from "./scenario.ts";
import { exampleData } from "./seed.ts";

export interface AskedPost {
  thread: string;
  post: string;
  question?: string;
  questions: string[];
  warnings?: string[];
}

export interface AskWith {
  title?: string;
  template?: string;
  session?: SessionKey;
  /** Another version of this artifact instead of a new one. */
  artifact?: string;
  review?: boolean;
  data?: Record<string, unknown>;
}

/** Posts filled template with questions through the real CLI. */
export async function postAsking(app: App, questions: object[], o: AskWith = {}): Promise<AskedPost> {
  // The same post twice would be taken for a retry and return the first artifact.
  const retry = randomUUID();
  const template = o.template ?? "incident";
  const data = { ...(await exampleData(template)), ...o.data };
  const to = o.artifact ? ["--artifact", o.artifact] : ["--new"];
  const args = [
    "post",
    ...to,
    "--title",
    o.title ?? "Webhook outage",
    "--template",
    template,
    "--data",
    JSON.stringify(data),
    "--retry-id",
    retry,
  ];
  if (questions.length) args.push("--ask", JSON.stringify(questions));
  if (o.review) args.push("--review");
  return app.agent(o.session ?? "s1").json<AskedPost>(args);
}

export async function openPost(page: Page, p: { thread: string }): Promise<void> {
  await page.goto(`/t/${p.thread}`);
  await page.getByRole("heading", { level: 1 }).first().waitFor();
}
