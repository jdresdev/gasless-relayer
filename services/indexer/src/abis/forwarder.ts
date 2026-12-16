/** Subset of the GaslessForwarder (OpenZeppelin ERC2771Forwarder) ABI the indexer consumes. */
export const forwarderAbi = [
  {
    type: "event",
    name: "ExecutedForwardRequest",
    inputs: [
      { name: "signer", type: "address", indexed: true },
      { name: "nonce", type: "uint256", indexed: false },
      { name: "success", type: "bool", indexed: false },
    ],
    anonymous: false,
  },
] as const;
