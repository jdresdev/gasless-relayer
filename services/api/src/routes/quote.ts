import type { Address } from "viem";
import { isAddress } from "viem";
import type { FastifyPluginCallbackZod } from "fastify-type-provider-zod";
import { z } from "zod";

import { ApiError } from "../errors.js";
import {
  CallRevertedError,
  UpstreamError,
  type QuoteSource,
} from "../quote-source.js";

/** Longest calldata a quote accepts. Calldata travels in the query string, which has a size limit. */
const MAX_DATA_BYTES = 4_096;

export interface QuoteRouteOptions {
  source: QuoteSource;
  chainId: number;
  forwarder: Address;
  /** How long a quoted request stays valid, in seconds. */
  deadlineSeconds: number;
  /** Percentage added on top of the estimated gas. */
  gasBufferPercent: number;
  /** Clock in milliseconds; replaced in tests. */
  now?: () => number;
}

const address = z
  .string()
  .refine(
    (value) => isAddress(value, { strict: false }),
    "must be a 0x-prefixed 20-byte address",
  )
  .transform((value) => value.toLowerCase() as Address);

const calldata = z
  .string()
  .regex(/^0x([0-9a-fA-F]{2})*$/, "must be 0x followed by whole bytes of hex")
  .max(
    2 + 2 * MAX_DATA_BYTES,
    `must be at most ${String(MAX_DATA_BYTES)} bytes`,
  )
  .transform((value) => value as `0x${string}`);

const querySchema = z.object({ from: address, to: address, data: calldata });

const responseSchema = z.object({
  /** The signer's next forwarder nonce, as a decimal string because it is a uint256. */
  nonce: z.string(),
  /** Unix timestamp in seconds: the latest moment the request can be executed. */
  deadline: z.number().int(),
  /** Gas to put in the request, with the buffer already added. */
  gas: z.number().int(),
  /** EIP-712 domain: the contract to sign for and the chain it lives on. */
  forwarder: z.string(),
  chainId: z.number().int(),
});

/** `estimate` plus `percent` percent, rounded up. */
function withBuffer(estimate: bigint, percent: number): bigint {
  return estimate + (estimate * BigInt(percent) + 99n) / 100n;
}

/**
 * Everything the frontend needs to build a forward request: the signer's next
 * nonce, a deadline, the gas for the call and the EIP-712 domain. It reads the
 * chain; nothing is stored.
 */
export const quoteRoutes: FastifyPluginCallbackZod<QuoteRouteOptions> = (
  app,
  options,
  done,
) => {
  const now = options.now ?? Date.now;

  app.get(
    "/quote",
    { schema: { querystring: querySchema, response: { 200: responseSchema } } },
    async (request, reply) => {
      const { from, to, data } = request.query;

      let nonce: bigint;
      let estimate: bigint;
      try {
        [nonce, estimate] = await Promise.all([
          options.source.forwarderNonce(from),
          options.source.estimateCallGas({ from, to, data }),
        ]);
      } catch (error) {
        if (error instanceof CallRevertedError) {
          throw new ApiError(
            422,
            "CALL_REVERTS",
            "The call would revert, so it cannot be sponsored",
            { cause: error },
          );
        }
        if (error instanceof UpstreamError) {
          throw new ApiError(
            502,
            "UPSTREAM_UNAVAILABLE",
            "The chain node could not be reached",
            { cause: error },
          );
        }
        throw error;
      }

      void reply.header("cache-control", "no-store");
      return {
        nonce: nonce.toString(),
        deadline: Math.floor(now() / 1000) + options.deadlineSeconds,
        gas: Number(withBuffer(estimate, options.gasBufferPercent)),
        forwarder: options.forwarder,
        chainId: options.chainId,
      };
    },
  );
  done();
};
