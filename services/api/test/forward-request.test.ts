import { privateKeyToAccount } from "viem/accounts";
import { describe, expect, it } from "vitest";
import {
  FORWARDER_NAME,
  FORWARDER_VERSION,
  FORWARD_REQUEST_TYPES,
  verifyForwardRequest,
  type ForwardRequest,
  type ForwarderDomain,
} from "../src/forward-request.js";
import type { Address, Hex } from "viem";

// Throwaway keys, used only in tests.
const signer = privateKeyToAccount(
  "0x59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d",
);
const other = privateKeyToAccount(
  "0x5de4111afa1a4b94908f83103eb1f1706367c2e68ca870fc3fb9a804cdab365a",
);

const FORWARDER: Address = "0x1111111111111111111111111111111111111111";
const domain: ForwarderDomain = {
  chainId: 11155111,
  verifyingContract: FORWARDER,
};
const NOW = 1_800_000_000;

const request: ForwardRequest = {
  from: signer.address,
  to: "0x2222222222222222222222222222222222222222",
  value: 0n,
  gas: 100_000n,
  nonce: 7n,
  deadline: NOW + 600,
  data: "0xdeadbeef",
};

function sign(
  message: ForwardRequest,
  account = signer,
  d: ForwarderDomain = domain,
): Promise<Hex> {
  return account.signTypedData({
    domain: {
      name: FORWARDER_NAME,
      version: FORWARDER_VERSION,
      chainId: d.chainId,
      verifyingContract: d.verifyingContract,
    },
    types: FORWARD_REQUEST_TYPES,
    primaryType: "ForwardRequest",
    message,
  });
}

function verify(req: ForwardRequest, signature: Hex, d = domain, now = NOW) {
  return verifyForwardRequest({
    request: req,
    signature,
    domain: d,
    nowSeconds: now,
  });
}

describe("verifyForwardRequest", () => {
  it("accepts a valid signature", async () => {
    expect(await verify(request, await sign(request))).toEqual({ ok: true });
  });

  it("rejects a signature made by another key", async () => {
    const sig = await sign(request, other);
    expect(await verify(request, sig)).toEqual({
      ok: false,
      reason: "SIGNER_MISMATCH",
    });
  });

  const tampered: [string, Partial<ForwardRequest>][] = [
    ["from", { from: other.address }],
    ["to", { to: "0x3333333333333333333333333333333333333333" }],
    ["value", { value: 1n }],
    ["gas", { gas: 100_001n }],
    ["nonce", { nonce: 8n }],
    ["deadline", { deadline: NOW + 601 }],
    ["data", { data: "0xdeadbee0" }],
  ];
  it.each(tampered)("rejects a tampered %s", async (_field, change) => {
    const sig = await sign(request);
    expect(await verify({ ...request, ...change }, sig)).toEqual({
      ok: false,
      reason: "SIGNER_MISMATCH",
    });
  });

  it("rejects a signature for another chain id", async () => {
    const sig = await sign(request, signer, { ...domain, chainId: 1 });
    expect((await verify(request, sig)).ok).toBe(false);
  });

  it("rejects a signature for another verifying contract", async () => {
    const sig = await sign(request, signer, {
      ...domain,
      verifyingContract: "0x4444444444444444444444444444444444444444",
    });
    expect(await verify(request, sig)).toEqual({
      ok: false,
      reason: "SIGNER_MISMATCH",
    });
  });

  it("rejects when the signed nonce differs from the request nonce", async () => {
    const sig = await sign({ ...request, nonce: 6n });
    expect(await verify(request, sig)).toEqual({
      ok: false,
      reason: "SIGNER_MISMATCH",
    });
  });

  describe("malformed signatures", () => {
    it("rejects a signature that is too short", async () => {
      const sig = (await sign(request)).slice(0, -2) as Hex;
      expect(await verify(request, sig)).toEqual({
        ok: false,
        reason: "MALFORMED_SIGNATURE",
      });
    });

    it("rejects a signature that is too long", async () => {
      const sig = `${await sign(request)}00` as Hex;
      expect(await verify(request, sig)).toEqual({
        ok: false,
        reason: "MALFORMED_SIGNATURE",
      });
    });

    it.each(["00", "01", "1d", "ff"])("rejects bad v 0x%s", async (v) => {
      const sig = `${(await sign(request)).slice(0, -2)}${v}` as Hex;
      expect(await verify(request, sig)).toEqual({
        ok: false,
        reason: "MALFORMED_SIGNATURE",
      });
    });

    it("rejects a high-s (malleable) signature", async () => {
      const sig = await sign(request);
      const s = BigInt(`0x${sig.slice(66, 130)}`);
      const n =
        0xfffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd0364141n;
      const flippedS = (n - s).toString(16).padStart(64, "0");
      const v = sig.endsWith("1b") ? "1c" : "1b";
      const malleable = `${sig.slice(0, 66)}${flippedS}${v}` as Hex;
      expect(await verify(request, malleable)).toEqual({
        ok: false,
        reason: "MALFORMED_SIGNATURE",
      });
    });

    it("rejects an all-zero signature", async () => {
      const sig = `0x${"00".repeat(64)}1b` as Hex;
      expect(await verify(request, sig)).toEqual({
        ok: false,
        reason: "MALFORMED_SIGNATURE",
      });
    });
  });

  describe("deadline", () => {
    it("accepts a request whose deadline equals the current time", async () => {
      const r = { ...request, deadline: NOW };
      expect(await verify(r, await sign(r))).toEqual({ ok: true });
    });

    it("rejects an expired request", async () => {
      const r = { ...request, deadline: NOW - 1 };
      expect(await verify(r, await sign(r))).toEqual({
        ok: false,
        reason: "EXPIRED",
      });
    });
  });
});
