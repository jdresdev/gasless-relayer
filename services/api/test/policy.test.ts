import { getAddress, toFunctionSelector, type Address, type Hex } from "viem";
import { describe, expect, it } from "vitest";

import {
  checkPolicy,
  selectorOf,
  type PolicyRequest,
  type SponsorshipPolicy,
} from "../src/policy.js";

const TARGET: Address = "0x2222222222222222222222222222222222222222";
const SET_MESSAGE = toFunctionSelector("setMessage(string)");
const TRANSFER = toFunctionSelector("transfer(address,uint256)");

/** A policy that sponsors `setMessage` on TARGET up to 200k gas. */
const policy = (
  overrides: Partial<SponsorshipPolicy> = {},
): SponsorshipPolicy => ({
  target: TARGET,
  maxGas: 200_000n,
  allowedSelectors: [SET_MESSAGE],
  enabled: true,
  ...overrides,
});

/** A request that the policy above accepts. */
const request = (overrides: Partial<PolicyRequest> = {}): PolicyRequest => ({
  to: TARGET,
  value: 0n,
  gas: 100_000n,
  data: `${SET_MESSAGE}${"00".repeat(32)}` as Hex,
  ...overrides,
});

describe("selectorOf", () => {
  it("returns the first 4 bytes of the calldata", () => {
    expect(selectorOf(`${SET_MESSAGE}${"00".repeat(32)}` as Hex)).toBe(
      SET_MESSAGE,
    );
  });

  it("returns calldata of exactly 4 bytes as it is", () => {
    expect(selectorOf(SET_MESSAGE)).toBe(SET_MESSAGE);
  });

  it("returns undefined when there are fewer than 4 bytes", () => {
    expect(selectorOf("0x")).toBeUndefined();
    expect(selectorOf("0x123456")).toBeUndefined();
  });

  it("returns the selector in lowercase", () => {
    expect(selectorOf("0xA9059CBB00")).toBe("0xa9059cbb");
  });
});

describe("checkPolicy", () => {
  it("accepts a request that is inside the policy", () => {
    expect(checkPolicy(request(), policy())).toEqual({ ok: true });
  });

  describe("target", () => {
    it("rejects a target that has no policy", () => {
      expect(checkPolicy(request(), undefined)).toEqual({
        ok: false,
        reason: "TARGET_NOT_ALLOWED",
      });
    });

    it("rejects a target whose policy is disabled", () => {
      expect(checkPolicy(request(), policy({ enabled: false }))).toEqual({
        ok: false,
        reason: "TARGET_NOT_ALLOWED",
      });
    });

    it("rejects a policy that belongs to another target", () => {
      const other: Address = "0x3333333333333333333333333333333333333333";
      expect(checkPolicy(request({ to: other }), policy())).toEqual({
        ok: false,
        reason: "TARGET_NOT_ALLOWED",
      });
    });

    it("matches addresses regardless of letter case", () => {
      const target: Address = "0xabcdefabcdefabcdefabcdefabcdefabcdefabcd";
      const checksummed = getAddress(target);

      expect(
        checkPolicy(request({ to: checksummed }), policy({ target })),
      ).toEqual({ ok: true });
    });
  });

  describe("selector", () => {
    it("rejects a selector the policy does not list", () => {
      const data = `${TRANSFER}${"00".repeat(64)}` as Hex;

      expect(checkPolicy(request({ data }), policy())).toEqual({
        ok: false,
        reason: "SELECTOR_NOT_ALLOWED",
      });
    });

    it("accepts any of several listed selectors", () => {
      const data = `${TRANSFER}${"00".repeat(64)}` as Hex;

      expect(
        checkPolicy(
          request({ data }),
          policy({ allowedSelectors: [SET_MESSAGE, TRANSFER] }),
        ),
      ).toEqual({ ok: true });
    });

    it("matches selectors regardless of letter case", () => {
      const upper = `0x${SET_MESSAGE.slice(2).toUpperCase()}` as const;

      expect(
        checkPolicy(request(), policy({ allowedSelectors: [upper] })),
      ).toEqual({ ok: true });
    });

    it("rejects everything when the policy lists no selector", () => {
      expect(checkPolicy(request(), policy({ allowedSelectors: [] }))).toEqual({
        ok: false,
        reason: "SELECTOR_NOT_ALLOWED",
      });
    });

    it.each<[Hex]>([["0x"], ["0x123456"]])(
      "rejects calldata without a selector (%s)",
      (data) => {
        expect(checkPolicy(request({ data }), policy())).toEqual({
          ok: false,
          reason: "SELECTOR_NOT_ALLOWED",
        });
      },
    );
  });

  describe("gas", () => {
    it("accepts gas equal to the maximum", () => {
      expect(checkPolicy(request({ gas: 200_000n }), policy())).toEqual({
        ok: true,
      });
    });

    it("rejects gas above the maximum", () => {
      expect(checkPolicy(request({ gas: 200_001n }), policy())).toEqual({
        ok: false,
        reason: "GAS_TOO_HIGH",
      });
    });
  });

  describe("value", () => {
    it("rejects a non-zero value", () => {
      expect(checkPolicy(request({ value: 1n }), policy())).toEqual({
        ok: false,
        reason: "VALUE_NOT_ZERO",
      });
    });
  });

  describe("order of the checks", () => {
    const badSelector = `${TRANSFER}${"00".repeat(64)}` as Hex;

    it("reports the target before anything else", () => {
      const all = request({ data: badSelector, gas: 999_999n, value: 1n });

      expect(checkPolicy(all, undefined)).toEqual({
        ok: false,
        reason: "TARGET_NOT_ALLOWED",
      });
    });

    it("reports the selector before gas and value", () => {
      const all = request({ data: badSelector, gas: 999_999n, value: 1n });

      expect(checkPolicy(all, policy())).toEqual({
        ok: false,
        reason: "SELECTOR_NOT_ALLOWED",
      });
    });

    it("reports gas before value", () => {
      const both = request({ gas: 999_999n, value: 1n });

      expect(checkPolicy(both, policy())).toEqual({
        ok: false,
        reason: "GAS_TOO_HIGH",
      });
    });
  });
});
