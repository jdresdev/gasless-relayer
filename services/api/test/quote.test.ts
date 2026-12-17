import type { FastifyInstance } from "fastify";
import type { Address, Hex } from "viem";
import { afterEach, describe, expect, it } from "vitest";

import { buildApp } from "../src/app.js";
import {
  CallRevertedError,
  UpstreamError,
  type QuoteSource,
} from "../src/quote-source.js";

const FORWARDER: Address = "0x5fbdb2315678afecb367f032d93f642f64180aa3";
const SIGNER = "0x70997970C51812dc3A010C7d01b50e0d17dc79C8";
const TARGET = "0xE7f1725E7734CE288F8367e1Bb143E90bb3F0512";
const NOW_MS = 1_800_000_000_000;

interface Estimate {
  from: Address;
  to: Address;
  data: Hex;
}

/** A source that answers from memory and records what it was asked. */
function fakeSource(overrides: Partial<QuoteSource> = {}) {
  const nonceQueries: Address[] = [];
  const estimates: Estimate[] = [];
  const source: QuoteSource = {
    forwarderNonce: (from) => {
      nonceQueries.push(from);
      return Promise.resolve(12n);
    },
    estimateCallGas: (call) => {
      estimates.push(call);
      return Promise.resolve(100_000n);
    },
    ...overrides,
  };
  return { source, nonceQueries, estimates };
}

describe("GET /quote", () => {
  let app: FastifyInstance;

  function startWith(source: QuoteSource, gasBufferPercent = 20) {
    app = buildApp({
      quote: {
        source,
        chainId: 31_337,
        forwarder: FORWARDER,
        deadlineSeconds: 600,
        gasBufferPercent,
        now: () => NOW_MS,
      },
    });
    return app;
  }

  function quote(query: Record<string, string>) {
    return app.inject({ method: "GET", url: "/quote", query });
  }

  afterEach(async () => {
    await app.close();
  });

  it("returns the nonce, a deadline, the gas and the signing domain", async () => {
    startWith(fakeSource().source);

    const res = await quote({ from: SIGNER, to: TARGET, data: "0xa9059cbb" });

    expect(res.statusCode).toBe(200);
    expect(res.json()).toEqual({
      nonce: "12",
      deadline: NOW_MS / 1000 + 600,
      gas: 120_000,
      forwarder: FORWARDER,
      chainId: 31_337,
    });
  });

  it("asks the source with lowercase addresses and the calldata as sent", async () => {
    const { source, nonceQueries, estimates } = fakeSource();
    startWith(source);

    await quote({ from: SIGNER, to: TARGET, data: "0xA9059CBB" });

    expect(nonceQueries).toEqual([SIGNER.toLowerCase()]);
    expect(estimates).toEqual([
      {
        from: SIGNER.toLowerCase(),
        to: TARGET.toLowerCase(),
        data: "0xA9059CBB",
      },
    ]);
  });

  it("accepts empty calldata", async () => {
    startWith(fakeSource().source);

    const res = await quote({ from: SIGNER, to: TARGET, data: "0x" });

    expect(res.statusCode).toBe(200);
  });

  it("returns a nonce wider than a JavaScript number without losing digits", async () => {
    startWith(
      fakeSource({ forwarderNonce: () => Promise.resolve(2n ** 255n + 1n) })
        .source,
    );

    const res = await quote({ from: SIGNER, to: TARGET, data: "0x" });

    expect(res.json<{ nonce: string }>().nonce).toBe(
      (2n ** 255n + 1n).toString(),
    );
  });

  it.each([
    [100_001n, 20, 120_002],
    [100_000n, 0, 100_000],
    [21_000n, 100, 42_000],
  ])(
    "adds the buffer to %s gas with %s percent, rounding up",
    async (estimate, percent, expected) => {
      startWith(
        fakeSource({ estimateCallGas: () => Promise.resolve(estimate) }).source,
        percent,
      );

      const res = await quote({ from: SIGNER, to: TARGET, data: "0x" });

      expect(res.json<{ gas: number }>().gas).toBe(expected);
    },
  );

  it("is never cached", async () => {
    startWith(fakeSource().source);

    const res = await quote({ from: SIGNER, to: TARGET, data: "0x" });

    expect(res.headers["cache-control"]).toBe("no-store");
  });

  describe("validation", () => {
    it.each([
      ["a missing from", { to: TARGET, data: "0x" }],
      ["a missing to", { from: SIGNER, data: "0x" }],
      ["a missing data", { from: SIGNER, to: TARGET }],
      ["a short address", { from: "0x1234", to: TARGET, data: "0x" }],
      [
        "an address without 0x",
        { from: SIGNER.slice(2), to: TARGET, data: "0x" },
      ],
      ["calldata without 0x", { from: SIGNER, to: TARGET, data: "a9059cbb" }],
      ["calldata of half a byte", { from: SIGNER, to: TARGET, data: "0xabc" }],
      ["calldata that is not hex", { from: SIGNER, to: TARGET, data: "0xzz" }],
      [
        "calldata over the limit",
        { from: SIGNER, to: TARGET, data: `0x${"ab".repeat(4_097)}` },
      ],
    ])("rejects %s with 400 and never calls the chain", async (_, query) => {
      const { source, nonceQueries, estimates } = fakeSource();
      startWith(source);

      const res = await quote(query);

      expect(res.statusCode).toBe(400);
      expect(res.json<{ error: { code: string } }>().error.code).toBe(
        "VALIDATION_ERROR",
      );
      expect(nonceQueries).toHaveLength(0);
      expect(estimates).toHaveLength(0);
    });

    it("accepts calldata at the limit", async () => {
      startWith(fakeSource().source);

      const res = await quote({
        from: SIGNER,
        to: TARGET,
        data: `0x${"ab".repeat(4_096)}`,
      });

      expect(res.statusCode).toBe(200);
    });
  });

  describe("when the chain cannot answer", () => {
    it("answers 422 CALL_REVERTS when the call would revert", async () => {
      startWith(
        fakeSource({
          estimateCallGas: () =>
            Promise.reject(new CallRevertedError("the call would revert")),
        }).source,
      );

      const res = await quote({ from: SIGNER, to: TARGET, data: "0x" });

      expect(res.statusCode).toBe(422);
      expect(res.json<{ error: { code: string } }>().error.code).toBe(
        "CALL_REVERTS",
      );
    });

    it("answers 502 UPSTREAM_UNAVAILABLE without leaking the node's error", async () => {
      startWith(
        fakeSource({
          forwarderNonce: () =>
            Promise.reject(
              new UpstreamError("could not read the nonce", {
                cause: new Error("connect ECONNREFUSED 10.0.0.7:8545"),
              }),
            ),
        }).source,
      );

      const res = await quote({ from: SIGNER, to: TARGET, data: "0x" });

      expect(res.statusCode).toBe(502);
      expect(res.json<{ error: { code: string } }>().error.code).toBe(
        "UPSTREAM_UNAVAILABLE",
      );
      expect(res.body).not.toContain("10.0.0.7");
    });

    it("answers a generic 500 for an unexpected failure", async () => {
      startWith(
        fakeSource({
          forwarderNonce: () => Promise.reject(new Error("secret detail")),
        }).source,
      );

      const res = await quote({ from: SIGNER, to: TARGET, data: "0x" });

      expect(res.statusCode).toBe(500);
      expect(res.body).not.toContain("secret detail");
    });
  });

  it("is not registered when the app has no chain access", async () => {
    app = buildApp();

    const res = await app.inject({ method: "GET", url: "/quote" });

    expect(res.statusCode).toBe(404);
  });
});
