import { describe, expect, it } from "vitest";

import { ConfigError } from "../src/config.js";
import { loadChainConfig } from "../src/chain-config.js";

const VALID = {
  RPC_URL: "https://sepolia.example.org/key",
  CHAIN_ID: "11155111",
  FORWARDER_ADDRESS: "0x5FbDB2315678afecb367f032d93F642f64180aa3",
};

describe("loadChainConfig", () => {
  it("parses the required variables and applies the defaults", () => {
    expect(loadChainConfig(VALID)).toEqual({
      RPC_URL: "https://sepolia.example.org/key",
      CHAIN_ID: 11_155_111,
      FORWARDER_ADDRESS: "0x5fbdb2315678afecb367f032d93f642f64180aa3",
      QUOTE_DEADLINE_SECONDS: 600,
      QUOTE_GAS_BUFFER_PERCENT: 20,
    });
  });

  it("reads the optional quote settings", () => {
    const config = loadChainConfig({
      ...VALID,
      QUOTE_DEADLINE_SECONDS: "120",
      QUOTE_GAS_BUFFER_PERCENT: "0",
    });

    expect(config.QUOTE_DEADLINE_SECONDS).toBe(120);
    expect(config.QUOTE_GAS_BUFFER_PERCENT).toBe(0);
  });

  it("lists every missing variable at once", () => {
    expect(() => loadChainConfig({})).toThrow(ConfigError);
    expect(() => loadChainConfig({})).toThrow(
      /RPC_URL[\s\S]*CHAIN_ID[\s\S]*FORWARDER_ADDRESS/,
    );
  });

  it.each([
    ["RPC_URL", "ws://node:8546"],
    ["RPC_URL", "not a url"],
    ["CHAIN_ID", "0"],
    ["CHAIN_ID", "sepolia"],
    ["FORWARDER_ADDRESS", "0x1234"],
    ["FORWARDER_ADDRESS", "5FbDB2315678afecb367f032d93F642f64180aa3"],
    ["QUOTE_DEADLINE_SECONDS", "29"],
    ["QUOTE_DEADLINE_SECONDS", "3601"],
    ["QUOTE_GAS_BUFFER_PERCENT", "101"],
    ["QUOTE_GAS_BUFFER_PERCENT", "-1"],
  ])("rejects %s=%s and names the variable", (name, value) => {
    expect(() => loadChainConfig({ ...VALID, [name]: value })).toThrow(
      new RegExp(name),
    );
  });
});
