import { describe, expect, it } from "vitest";

import { ConfigError, loadConfig } from "../src/config.js";

describe("loadConfig", () => {
  it("applies defaults when variables are unset", () => {
    expect(loadConfig({})).toEqual({
      NODE_ENV: "development",
      HOST: "0.0.0.0",
      PORT: 3000,
      LOG_LEVEL: "info",
      CORS_ORIGINS: [],
      BODY_LIMIT_BYTES: 16_384,
      RATE_LIMIT_MAX: 100,
      RATE_LIMIT_WINDOW_MS: 60_000,
      TRUST_PROXY: false,
    });
  });

  it("coerces PORT from a string", () => {
    expect(loadConfig({ PORT: "8080" }).PORT).toBe(8080);
  });

  it.each([["0"], ["65536"], ["3.5"], ["http"]])("rejects PORT=%s", (port) => {
    expect(() => loadConfig({ PORT: port })).toThrow(ConfigError);
  });

  it("rejects an unknown LOG_LEVEL and names the variable", () => {
    expect(() => loadConfig({ LOG_LEVEL: "verbose" })).toThrow(/LOG_LEVEL/);
  });

  it("parses a comma-separated CORS_ORIGINS list", () => {
    const config = loadConfig({
      CORS_ORIGINS: "https://a.example, http://localhost:3001",
    });

    expect(config.CORS_ORIGINS).toEqual([
      "https://a.example",
      "http://localhost:3001",
    ]);
  });

  it.each([["*"], ["https://a.example/path"], ["not a url"]])(
    "rejects CORS_ORIGINS=%s",
    (origins) => {
      expect(() => loadConfig({ CORS_ORIGINS: origins })).toThrow(
        /CORS_ORIGINS/,
      );
    },
  );

  it.each([["10"], ["2000000"], ["abc"]])(
    "rejects BODY_LIMIT_BYTES=%s",
    (v) => {
      expect(() => loadConfig({ BODY_LIMIT_BYTES: v })).toThrow(
        /BODY_LIMIT_BYTES/,
      );
    },
  );

  it("parses TRUST_PROXY as a boolean and rejects other values", () => {
    expect(loadConfig({ TRUST_PROXY: "true" }).TRUST_PROXY).toBe(true);
    expect(() => loadConfig({ TRUST_PROXY: "yes" })).toThrow(/TRUST_PROXY/);
  });
});
