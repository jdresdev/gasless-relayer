import { isAddressEqual, size, slice, type Address, type Hex } from "viem";

/**
 * What the relayer agrees to pay for on one target contract. It mirrors a row of
 * `sponsorship_policies` plus its rows in `policy_selectors`.
 */
export interface SponsorshipPolicy {
  /** Target contract, lowercase `0x` address. */
  target: Address;
  /** Largest `gas` a request to this target may ask for. */
  maxGas: bigint;
  /** Allowed function selectors (first 4 bytes of the calldata), `0x` + 8 hex digits. */
  allowedSelectors: Hex[];
  /** A disabled policy sponsors nothing. */
  enabled: boolean;
}

/** The fields of a forward request that the policy looks at. */
export interface PolicyRequest {
  to: Address;
  value: bigint;
  gas: bigint;
  data: Hex;
}

/** Why a request is not sponsored. */
export type PolicyRejection =
  | "TARGET_NOT_ALLOWED"
  | "SELECTOR_NOT_ALLOWED"
  | "GAS_TOO_HIGH"
  | "VALUE_NOT_ZERO";

export type PolicyDecision =
  { ok: true } | { ok: false; reason: PolicyRejection };

/** Length of a function selector, in bytes. */
const SELECTOR_BYTES = 4;

const reject = (reason: PolicyRejection): PolicyDecision => ({
  ok: false,
  reason,
});

/**
 * The function selector of `data`: its first 4 bytes, as lowercase `0x` + 8 hex digits.
 * Returns `undefined` when `data` is shorter than 4 bytes, because then there is no selector.
 */
export function selectorOf(data: Hex): Hex | undefined {
  if (size(data) < SELECTOR_BYTES) return undefined;
  return slice(data, 0, SELECTOR_BYTES).toLowerCase() as Hex;
}

/**
 * Decides whether the relayer pays for `request`. `policy` is the policy of `request.to`, or `undefined`
 * when that target has none. When several checks fail, the first one in this order is reported:
 * target, selector, gas, value.
 */
export function checkPolicy(
  request: PolicyRequest,
  policy: SponsorshipPolicy | undefined,
): PolicyDecision {
  // 1. The target must have an enabled policy. Addresses are compared ignoring letter case.
  if (
    policy === undefined ||
    !policy.enabled ||
    !isAddressEqual(policy.target, request.to)
  ) {
    return reject("TARGET_NOT_ALLOWED");
  }

  // 2. The selector of the call must be listed. Calldata without a selector never matches.
  const selector = selectorOf(request.data);
  const selectorAllowed =
    selector !== undefined &&
    policy.allowedSelectors.some(
      (allowed) => allowed.toLowerCase() === selector,
    );
  if (!selectorAllowed) {
    return reject("SELECTOR_NOT_ALLOWED");
  }

  // 3. The request may not ask for more gas than the policy allows. Equal to the maximum is accepted.
  if (request.gas > policy.maxGas) {
    return reject("GAS_TOO_HIGH");
  }

  // 4. The relayer never funds ETH transfers (D2).
  if (request.value !== 0n) {
    return reject("VALUE_NOT_ZERO");
  }

  return { ok: true };
}
