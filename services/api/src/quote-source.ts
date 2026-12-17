import {
  BaseError,
  concat,
  ExecutionRevertedError,
  parseAbi,
  type Address,
  type Hex,
  type PublicClient,
} from "viem";

/** What the quote endpoint needs to know from the chain. */
export interface QuoteSource {
  /** The forwarder's `nonces(from)`: the nonce the next request of `from` must carry. */
  forwarderNonce(from: Address): Promise<bigint>;
  /**
   * Gas the forwarder's call to `to` would use for `data` on behalf of `from`.
   * Throws CallRevertedError when that call would revert, and UpstreamError
   * when the node cannot answer.
   */
  estimateCallGas(call: {
    from: Address;
    to: Address;
    data: Hex;
  }): Promise<bigint>;
}

/** The call the request describes would revert, so sponsoring it would only burn gas. */
export class CallRevertedError extends Error {
  override readonly name = "CallRevertedError";
}

/** The node did not answer, or answered with something unusable. */
export class UpstreamError extends Error {
  override readonly name = "UpstreamError";
}

const forwarderAbi = parseAbi([
  "function nonces(address owner) view returns (uint256)",
]);

/**
 * Reads from the chain through viem. The estimate is the gas of a transaction
 * sent by the forwarder itself, with the signer appended to the calldata
 * (ERC-2771). It also counts the 21,000 gas base cost that the inner call does
 * not pay, so it errs on the high side.
 */
export function createQuoteSource(
  client: Pick<PublicClient, "readContract" | "estimateGas">,
  forwarder: Address,
): QuoteSource {
  return {
    async forwarderNonce(from) {
      try {
        return await client.readContract({
          address: forwarder,
          abi: forwarderAbi,
          functionName: "nonces",
          args: [from],
        });
      } catch (error) {
        throw new UpstreamError("could not read the forwarder nonce", {
          cause: error,
        });
      }
    },

    async estimateCallGas({ from, to, data }) {
      try {
        return await client.estimateGas({
          account: forwarder,
          to,
          data: concat([data, from]),
        });
      } catch (error) {
        if (
          error instanceof BaseError &&
          error.walk((cause) => cause instanceof ExecutionRevertedError) !==
            null
        ) {
          throw new CallRevertedError("the call would revert", {
            cause: error,
          });
        }
        throw new UpstreamError("could not estimate the gas", {
          cause: error,
        });
      }
    },
  };
}
