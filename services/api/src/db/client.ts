import { Kysely, PostgresDialect } from "kysely";
import pg from "pg";
import type { DB } from "./types.js";

export type Database = Kysely<DB>;

/**
 * Creates the query builder over a connection pool. Call `destroy()` on the
 * result when done; it closes the pool.
 */
export function createDatabase(connectionString: string): Database {
  return new Kysely<DB>({
    dialect: new PostgresDialect({
      pool: new pg.Pool({ connectionString, max: 10 }),
    }),
  });
}
