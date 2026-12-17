import { execFileSync } from "node:child_process";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { PostgreSqlContainer } from "@testcontainers/postgresql";
import { createDatabase, type Database } from "../../src/db/client.js";

const MIGRATIONS_DIR = fileURLToPath(
  new URL("../../../../db/migrations", import.meta.url),
);

// The dbmate npm package is a thin launcher; run its script with this Node.
const DBMATE_CLI = join(
  dirname(createRequire(import.meta.url).resolve("dbmate/package.json")),
  "dist",
  "cli.js",
);

export interface TestDatabase {
  db: Database;
  /** Closes the pool and removes the container. */
  stop: () => Promise<void>;
}

/**
 * Starts a throwaway Postgres, applies the repository migrations with dbmate
 * and returns a query builder connected to it. Each test file starts its own,
 * so suites never share state. Needs Docker.
 */
export async function startTestDatabase(): Promise<TestDatabase> {
  const container = await new PostgreSqlContainer("postgres:16-alpine")
    .withDatabase("gasless")
    .withUsername("gasless")
    .withPassword("gasless")
    .start();

  try {
    execFileSync(
      process.execPath,
      [
        DBMATE_CLI,
        "--migrations-dir",
        MIGRATIONS_DIR,
        "--no-dump-schema",
        "up",
      ],
      {
        env: {
          ...process.env,
          DATABASE_URL: `${container.getConnectionUri()}?sslmode=disable`,
        },
        stdio: "pipe",
      },
    );
  } catch (error) {
    await container.stop();
    throw error;
  }

  const db = createDatabase(container.getConnectionUri());
  return {
    db,
    stop: async () => {
      await db.destroy();
      await container.stop();
    },
  };
}
