import { describe, expect, it } from "vitest";

import { ConfigError, loadConfig } from "../src/env.js";

const valid = {
  DATABASE_URL: "postgres://user:pass@127.0.0.1:5432/db",
  DATABASE_SCHEMA: "ponder",
  RPC_URL: "https://rpc.example.com",
  FORWARDER_ADDRESS: "0xAbCdEf0123456789aBcDeF0123456789ABcdEF01",
  FORWARDER_START_BLOCK: "123",
};

describe("loadConfig", () => {
  it("applies defaults and normalizes values", () => {
    expect(loadConfig(valid)).toEqual({
      DATABASE_URL: valid.DATABASE_URL,
      DATABASE_SCHEMA: "ponder",
      RPC_URL: valid.RPC_URL,
      CHAIN_ID: 11_155_111,
      FORWARDER_ADDRESS: "0xabcdef0123456789abcdef0123456789abcdef01",
      FORWARDER_START_BLOCK: 123,
    });
  });

  it("reports every invalid variable", () => {
    let message = "";
    try {
      loadConfig({ FORWARDER_ADDRESS: "0x123", FORWARDER_START_BLOCK: "-1" });
    } catch (error) {
      expect(error).toBeInstanceOf(ConfigError);
      message = (error as ConfigError).message;
    }
    for (const name of [
      "DATABASE_URL",
      "DATABASE_SCHEMA",
      "RPC_URL",
      "FORWARDER_ADDRESS",
      "FORWARDER_START_BLOCK",
    ]) {
      expect(message).toContain(name);
    }
  });

  it("rejects unsafe or shared schema names", () => {
    for (const DATABASE_SCHEMA of ["ponder; drop", "public"]) {
      expect(() => loadConfig({ ...valid, DATABASE_SCHEMA })).toThrow(
        ConfigError,
      );
    }
  });
});
