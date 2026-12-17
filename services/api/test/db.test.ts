import { sql } from "kysely";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { startTestDatabase, type TestDatabase } from "./support/database.js";

describe("database client", () => {
  let database: TestDatabase;

  beforeAll(async () => {
    database = await startTestDatabase();
  });

  afterAll(async () => {
    await database.stop();
  });

  it("queries a migrated database", async () => {
    const settings = await database.db
      .selectFrom("sponsorship_settings")
      .select(["global_budget_wei", "budget_window_seconds"])
      .execute();

    expect(settings).toEqual([
      { global_budget_wei: "100000000000000000", budget_window_seconds: 86400 },
    ]);
  });

  it("has every migration applied", async () => {
    const { rows } = await sql<{ count: string }>`
      SELECT count(*) AS count FROM schema_migrations
    `.execute(database.db);

    expect(Number(rows[0]?.count)).toBeGreaterThanOrEqual(3);
  });
});
