import { execFile } from "node:child_process";
import { randomBytes } from "node:crypto";
import { promisify } from "node:util";

export type DatabaseKind = "sqlite" | "postgres";

/** An empty database for one server. */
interface Database {
  /** What the server needs to use it. */
  readonly env: Record<string, string>;
  drop(): Promise<void>;
}

/**
 * SQLite needs nothing: the server makes the file in its own folder. For
 * Postgres, CADENZA_E2E_POSTGRES is a server's URL without a database, and
 * CADENZA_E2E_PSQL the command that runs psql on it as a user who may make
 * databases.
 */
export async function newDatabase(kind: DatabaseKind): Promise<Database> {
  if (kind === "sqlite") return { env: {}, drop: async () => {} };
  const server = process.env.CADENZA_E2E_POSTGRES;
  const psql = process.env.CADENZA_E2E_PSQL?.split(" ");
  if (!server || !psql) {
    throw new Error(
      "the postgres project needs CADENZA_E2E_POSTGRES and CADENZA_E2E_PSQL: run scripts/e2e-together.sh, or pass --project sqlite",
    );
  }
  const name = `together_${randomBytes(6).toString("hex")}`;
  const sql = async (statement: string) => {
    const [command = "psql", ...args] = psql;
    await promisify(execFile)(command, [...args, "-v", "ON_ERROR_STOP=1", "-qc", statement]);
  };
  await sql(`CREATE DATABASE ${name}`);
  return { env: { CADENZA_DATABASE: `${server}/${name}?sslmode=disable` }, drop: () => sql(`DROP DATABASE ${name} WITH (FORCE)`) };
}
