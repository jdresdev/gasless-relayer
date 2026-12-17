import { defineConfig } from "vitest/config";

export default defineConfig({
  test: {
    include: ["test/**/*.test.ts"],
    environment: "node",
    // Starting a Postgres container takes a while on a cold machine.
    hookTimeout: 120_000,
  },
});
