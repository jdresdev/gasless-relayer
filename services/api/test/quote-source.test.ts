import { createPublicClient, custom, type Address, type Hex } from "viem";
import { foundry } from "viem/chains";
import { describe, expect, it } from "vitest";

import {
  CallRevertedError,
  createQuoteSource,
  UpstreamError,
} from "../src/quote-source.js";

const FORWARDER: Address = "0x5fbdb2315678afecb367f032d93f642f64180aa3";
const SIGNER: Address = "0x70997970c51812dc3a010c7d01b50e0d17dc79c8";
const TARGET: Address = "0xe7f1725e7734ce288f8367e1bb143e90bb3f0512";
/** Selector of `nonces(address)`. */
const NONCES_SELECTOR = "0x7ecebe00";

interface Call {
  method: string;
  params: unknown;
}

/** A viem client whose node is `answer`; every JSON-RPC call is recorded. */
function clientWith(answer: (call: Call) => unknown) {
  const calls: Call[] = [];
  const client = createPublicClient({
    chain: foundry,
    // No retries: a failing node should fail the test at once.
    transport: custom(
      {
        request: (args: { method: string; params?: unknown }) => {
          const call: Call = { method: args.method, params: args.params };
          calls.push(call);
          return Promise.resolve(answer(call));
        },
      },
      { retryCount: 0 },
    ),
  });
  return { client, calls };
}

const word = (value: bigint): Hex =>
  `0x${value.toString(16).padStart(64, "0")}`;

describe("forwarderNonce", () => {
  it("asks the forwarder for nonces(from) and decodes the answer", async () => {
    const { client, calls } = clientWith(() => word(12n));

    const nonce = await createQuoteSource(client, FORWARDER).forwarderNonce(
      SIGNER,
    );

    expect(nonce).toBe(12n);
    const [call] = calls;
    expect(call?.method).toBe("eth_call");
    const [tx] = call?.params as [{ to: string; data: string }];
    expect(tx.to.toLowerCase()).toBe(FORWARDER);
    expect(tx.data).toBe(
      `${NONCES_SELECTOR}${"0".repeat(24)}${SIGNER.slice(2)}`,
    );
  });

  it("decodes a nonce wider than a JavaScript number", async () => {
    const { client } = clientWith(() => word(2n ** 200n));

    expect(
      await createQuoteSource(client, FORWARDER).forwarderNonce(SIGNER),
    ).toBe(2n ** 200n);
  });

  it("reports an unreachable node as an UpstreamError", async () => {
    const { client } = clientWith(() => {
      throw new Error("connect ECONNREFUSED");
    });

    await expect(
      createQuoteSource(client, FORWARDER).forwarderNonce(SIGNER),
    ).rejects.toBeInstanceOf(UpstreamError);
  });
});

describe("estimateCallGas", () => {
  it("estimates the forwarder's call with the signer appended to the calldata", async () => {
    const { client, calls } = clientWith(() => "0x1fbd0");

    const gas = await createQuoteSource(client, FORWARDER).estimateCallGas({
      from: SIGNER,
      to: TARGET,
      data: "0xa9059cbb",
    });

    expect(gas).toBe(130_000n);
    const [call] = calls;
    expect(call?.method).toBe("eth_estimateGas");
    const [tx] = call?.params as [{ from: string; to: string; data: string }];
    expect(tx.from.toLowerCase()).toBe(FORWARDER);
    expect(tx.to.toLowerCase()).toBe(TARGET);
    expect(tx.data).toBe(`0xa9059cbb${SIGNER.slice(2)}`);
  });

  it("appends the signer to empty calldata", async () => {
    const { client, calls } = clientWith(() => "0x5208");

    await createQuoteSource(client, FORWARDER).estimateCallGas({
      from: SIGNER,
      to: TARGET,
      data: "0x",
    });

    const [tx] = calls[0]?.params as [{ data: string }];
    expect(tx.data).toBe(SIGNER);
  });

  it("reports a call that would revert as a CallRevertedError", async () => {
    const { client } = clientWith(() => {
      throw Object.assign(new Error("execution reverted"), { code: 3 });
    });

    await expect(
      createQuoteSource(client, FORWARDER).estimateCallGas({
        from: SIGNER,
        to: TARGET,
        data: "0xa9059cbb",
      }),
    ).rejects.toBeInstanceOf(CallRevertedError);
  });

  it("does not mistake an unreachable node for a revert", async () => {
    const { client } = clientWith(() => {
      throw new Error("connect ECONNREFUSED");
    });

    const failure = createQuoteSource(client, FORWARDER).estimateCallGas({
      from: SIGNER,
      to: TARGET,
      data: "0xa9059cbb",
    });

    await expect(failure).rejects.toBeInstanceOf(UpstreamError);
    await expect(failure).rejects.not.toBeInstanceOf(CallRevertedError);
  });
});
