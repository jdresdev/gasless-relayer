import type { FastifyInstance } from "fastify";
import type { ZodTypeProvider } from "fastify-type-provider-zod";
import { Writable } from "node:stream";
import { afterEach, describe, expect, it } from "vitest";
import { z } from "zod";

import { buildApp, type AppConfig } from "../src/app.js";
import { loadConfig } from "../src/config.js";
import type { ErrorBody } from "../src/errors.js";
import { createLogger } from "../src/logger.js";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

let app: FastifyInstance | undefined;

/** Builds an app with optional overrides plus two probe routes used by the tests. */
async function setup(overrides: Partial<AppConfig> = {}) {
  app = buildApp({ config: { ...loadConfig({}), ...overrides } });
  // Registered like real routes, after the rate limit plugin, so its hooks apply.
  app.register((instance, _opts, done) => {
    const typed = instance.withTypeProvider<ZodTypeProvider>();
    typed.post(
      "/echo",
      { schema: { body: z.object({ name: z.string().min(1) }) } },
      (request) => ({ name: request.body.name }),
    );
    typed.get("/boom", () => {
      throw new Error("database password is hunter2");
    });
    done();
  });
  await app.ready();
  return app;
}

afterEach(async () => {
  await app?.close();
  app = undefined;
});

describe("security headers and CORS", () => {
  it("sets helmet headers", async () => {
    const res = await (await setup()).inject({ url: "/health" });

    expect(res.headers["x-content-type-options"]).toBe("nosniff");
    expect(res.headers["x-powered-by"]).toBeUndefined();
  });

  it("answers an allowed origin with CORS headers", async () => {
    const res = await (
      await setup({ CORS_ORIGINS: ["https://app.example.com"] })
    ).inject({
      url: "/health",
      headers: { origin: "https://app.example.com" },
    });

    expect(res.headers["access-control-allow-origin"]).toBe(
      "https://app.example.com",
    );
  });

  it("sends no CORS headers to an origin outside the allowlist", async () => {
    const res = await (
      await setup({ CORS_ORIGINS: ["https://app.example.com"] })
    ).inject({ url: "/health", headers: { origin: "https://evil.example" } });

    expect(res.headers["access-control-allow-origin"]).toBeUndefined();
  });

  it("disables CORS when no origins are configured", async () => {
    const res = await (
      await setup()
    ).inject({
      url: "/health",
      headers: { origin: "https://app.example.com" },
    });

    expect(res.headers["access-control-allow-origin"]).toBeUndefined();
  });
});

describe("body limit", () => {
  it("rejects a body above the limit with 413", async () => {
    const res = await (
      await setup({ BODY_LIMIT_BYTES: 1_024 })
    ).inject({
      method: "POST",
      url: "/echo",
      payload: { name: "x".repeat(2_000) },
    });

    expect(res.statusCode).toBe(413);
    expect(res.json<ErrorBody>().error.code).toBe("PAYLOAD_TOO_LARGE");
  });
});

describe("rate limit", () => {
  it("answers 429 once the client exceeds the limit", async () => {
    const server = await setup({ RATE_LIMIT_MAX: 3 });
    const statuses: number[] = [];
    for (let i = 0; i < 5; i++) {
      const res = await server.inject({
        method: "POST",
        url: "/echo",
        payload: { name: "a" },
      });
      statuses.push(res.statusCode);
    }

    expect(statuses).toEqual([200, 200, 200, 429, 429]);
  });

  it("uses the uniform error body and a retry-after header", async () => {
    const server = await setup({ RATE_LIMIT_MAX: 1 });
    await server.inject({
      method: "POST",
      url: "/echo",
      payload: { name: "a" },
    });
    const res = await server.inject({
      method: "POST",
      url: "/echo",
      payload: { name: "a" },
    });

    expect(res.statusCode).toBe(429);
    expect(res.json<ErrorBody>().error.code).toBe("RATE_LIMITED");
    expect(res.headers["retry-after"]).toBeDefined();
  });

  it("never limits /health", async () => {
    const server = await setup({ RATE_LIMIT_MAX: 1 });
    const statuses = new Set<number>();
    for (let i = 0; i < 10; i++) {
      statuses.add((await server.inject({ url: "/health" })).statusCode);
    }

    expect([...statuses]).toEqual([200]);
  });

  it("limits unknown routes too", async () => {
    const server = await setup({ RATE_LIMIT_MAX: 2 });
    const statuses: number[] = [];
    for (let i = 0; i < 4; i++) {
      statuses.push((await server.inject({ url: "/nope" })).statusCode);
    }

    expect(statuses).toEqual([404, 404, 429, 429]);
  });
});

describe("request id", () => {
  it("generates one and echoes it when the client sends none", async () => {
    const res = await (await setup()).inject({ url: "/health" });

    expect(res.headers["x-request-id"]).toMatch(UUID);
  });

  it("keeps a plain id supplied by the client", async () => {
    const res = await (
      await setup()
    ).inject({
      url: "/health",
      headers: { "x-request-id": "client-trace-42" },
    });

    expect(res.headers["x-request-id"]).toBe("client-trace-42");
  });

  it.each([["has spaces in it"], ["x".repeat(65)], ["bad\u0001char"]])(
    "replaces an unsafe id (%j)",
    async (id) => {
      const res = await (
        await setup()
      ).inject({
        url: "/health",
        headers: { "x-request-id": id },
      });

      expect(res.headers["x-request-id"]).toMatch(UUID);
    },
  );
});

describe("error format", () => {
  it("answers validation failures with 400 and details", async () => {
    const res = await (
      await setup()
    ).inject({
      method: "POST",
      url: "/echo",
      payload: { name: "" },
    });

    expect(res.statusCode).toBe(400);
    const { error } = res.json<ErrorBody>();
    expect(error.code).toBe("VALIDATION_ERROR");
    expect(error.requestId).toBe(res.headers["x-request-id"]);
    expect(error.details?.[0]?.path).toBe("/name");
  });

  it("hides the message of unexpected errors", async () => {
    const res = await (await setup()).inject({ url: "/boom" });

    expect(res.statusCode).toBe(500);
    expect(res.json<ErrorBody>().error).toMatchObject({
      code: "INTERNAL_ERROR",
      message: "Internal server error",
    });
    expect(res.body).not.toContain("hunter2");
  });

  it("answers unknown routes with the uniform body", async () => {
    const res = await (await setup()).inject({ url: "/nope" });

    expect(res.statusCode).toBe(404);
    expect(res.json<ErrorBody>().error.code).toBe("NOT_FOUND");
  });
});

describe("log redaction", () => {
  it("replaces credentials before they are written", () => {
    let output = "";
    const sink = new Writable({
      write(chunk: Buffer, _encoding, callback) {
        output += chunk.toString();
        callback();
      },
    });

    createLogger("info", sink).info(
      {
        req: {
          headers: { authorization: "Bearer secret-token", cookie: "sid=abc" },
        },
      },
      "incoming",
    );

    expect(output).not.toContain("secret-token");
    expect(output).not.toContain("sid=abc");
    expect(output).toContain("[redacted]");
  });
});
