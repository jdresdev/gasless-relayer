import {
  hexToBigInt,
  isAddressEqual,
  recoverTypedDataAddress,
  size,
  slice,
  type Address,
  type Hex,
} from "viem";

/** EIP-712 domain name and version of the on-chain `GaslessForwarder`. */
export const FORWARDER_NAME = "GaslessForwarder";
export const FORWARDER_VERSION = "1";

/** EIP-712 type of a forwarder request, as in OpenZeppelin `ERC2771Forwarder`. */
export const FORWARD_REQUEST_TYPES = {
  ForwardRequest: [
    { name: "from", type: "address" },
    { name: "to", type: "address" },
    { name: "value", type: "uint256" },
    { name: "gas", type: "uint256" },
    { name: "nonce", type: "uint256" },
    { name: "deadline", type: "uint48" },
    { name: "data", type: "bytes" },
  ],
} as const;

/** The signed message. `nonce` is the signer's current forwarder nonce. */
export interface ForwardRequest {
  from: Address;
  to: Address;
  value: bigint;
  gas: bigint;
  nonce: bigint;
  /** Unix timestamp in seconds (uint48). */
  deadline: number;
  data: Hex;
}

/** Chain-specific part of the EIP-712 domain. */
export interface ForwarderDomain {
  chainId: number;
  verifyingContract: Address;
}

export type VerifyFailure =
  "MALFORMED_SIGNATURE" | "EXPIRED" | "SIGNER_MISMATCH";

export type VerifyResult = { ok: true } | { ok: false; reason: VerifyFailure };

// secp256k1 group order / 2. The forwarder (OpenZeppelin ECDSA) rejects
// signatures with a larger `s`, so they are refused here as well.
const HALF_CURVE_ORDER = hexToBigInt(
  "0x7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a0",
);

/** True for a 65-byte `r || s || v` signature the forwarder would accept. */
function isWellFormedSignature(signature: Hex): boolean {
  if (size(signature) !== 65) return false;
  const v = hexToBigInt(slice(signature, 64, 65));
  if (v !== 27n && v !== 28n) return false;
  return hexToBigInt(slice(signature, 32, 64)) <= HALF_CURVE_ORDER;
}

/**
 * Checks that `signature` is a valid EIP-712 signature of `request` by
 * `request.from` and that the deadline has not passed.
 *
 * `nowSeconds` is the current unix time. Like the forwarder, a request is
 * expired only when `deadline < now`.
 */
export async function verifyForwardRequest(params: {
  request: ForwardRequest;
  signature: Hex;
  domain: ForwarderDomain;
  nowSeconds: number;
}): Promise<VerifyResult> {
  const { request, signature, domain, nowSeconds } = params;

  if (!isWellFormedSignature(signature)) {
    return { ok: false, reason: "MALFORMED_SIGNATURE" };
  }

  let signer: Address;
  try {
    signer = await recoverTypedDataAddress({
      domain: {
        name: FORWARDER_NAME,
        version: FORWARDER_VERSION,
        chainId: domain.chainId,
        verifyingContract: domain.verifyingContract,
      },
      types: FORWARD_REQUEST_TYPES,
      primaryType: "ForwardRequest",
      message: request,
      signature,
    });
  } catch {
    // r/s that do not form a point on the curve cannot be recovered.
    return { ok: false, reason: "MALFORMED_SIGNATURE" };
  }

  if (!isAddressEqual(signer, request.from)) {
    return { ok: false, reason: "SIGNER_MISMATCH" };
  }
  if (request.deadline < nowSeconds) {
    return { ok: false, reason: "EXPIRED" };
  }
  return { ok: true };
}
