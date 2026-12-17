import { bytesToHex, hexToBytes, type Address, type Hex } from "viem";
import type { Selectable } from "kysely";
import type { Database } from "./db/client.js";
import type { RelayRequests } from "./db/types.js";

/** Lifecycle of a request. The API writes QUEUED; the relayer writes the rest (invariant 3). */
export type RelayRequestStatus =
  "QUEUED" | "CLAIMED" | "SUBMITTED" | "FAILED" | "DROPPED";

/** A stored request: the signed forward request plus what the relayer needs to pay for it. */
export interface RelayRequest {
  /** UUID. */
  id: string;
  /** Signer of the request (`from`), lowercase `0x` address. */
  signer: Address;
  /** The signer's forwarder nonce this request consumes. */
  forwarderNonce: bigint;
  /** Target contract (`to`), lowercase `0x` address. */
  target: Address;
  /** Always 0: the relayer never funds ETH transfers. */
  value: bigint;
  gas: bigint;
  /** Unix timestamp in seconds (uint48). */
  deadline: number;
  data: Hex;
  /** 65-byte `r || s || v` signature. */
  signature: Hex;
  policyId: number;
  /** Cost reserved against the budgets when the request was queued. */
  reservedWei: bigint;
  status: RelayRequestStatus;
  lastError: string | null;
  createdAt: Date;
  updatedAt: Date;
}

/** What the API supplies when it queues a request. The rest has defaults. */
export type NewRelayRequest = Pick<
  RelayRequest,
  | "signer"
  | "forwarderNonce"
  | "target"
  | "gas"
  | "deadline"
  | "data"
  | "signature"
  | "policyId"
  | "reservedWei"
>;

/** The signer already has a request with this forwarder nonce. */
export class DuplicateRequestError extends Error {
  override readonly name = "DuplicateRequestError";

  constructor(
    readonly signer: Address,
    readonly forwarderNonce: bigint,
  ) {
    super(`request ${signer}/${forwarderNonce.toString()} already exists`);
  }
}

export interface RequestsRepository {
  /**
   * Queues a request. Throws DuplicateRequestError when the signer already has
   * one with the same forwarder nonce, and lets any other database error through
   * (for example an unknown policy id).
   */
  insert(request: NewRelayRequest): Promise<RelayRequest>;
  /** `id` must be a UUID: Postgres rejects anything else. Resolves null when no request has it. */
  getById(id: string): Promise<RelayRequest | null>;
  getBySignerNonce(
    signer: Address,
    forwarderNonce: bigint,
  ): Promise<RelayRequest | null>;
}

const SIGNER_NONCE_CONSTRAINT = "relay_requests_signer_nonce_key";
const UNIQUE_VIOLATION = "23505";

function isSignerNonceViolation(error: unknown): boolean {
  return (
    typeof error === "object" &&
    error !== null &&
    "code" in error &&
    error.code === UNIQUE_VIOLATION &&
    "constraint" in error &&
    error.constraint === SIGNER_NONCE_CONSTRAINT
  );
}

/** Converts a database row into the domain type: numeric and int8 columns arrive as strings, bytea as a Buffer. */
function toRelayRequest(row: Selectable<RelayRequests>): RelayRequest {
  return {
    id: row.id,
    signer: row.signer as Address,
    forwarderNonce: BigInt(row.forwarder_nonce),
    target: row.target as Address,
    value: BigInt(row.value),
    gas: BigInt(row.gas),
    deadline: Number(row.deadline),
    data: bytesToHex(row.data),
    signature: bytesToHex(row.signature),
    policyId: Number(row.policy_id),
    reservedWei: BigInt(row.reserved_wei),
    status: row.status as RelayRequestStatus,
    lastError: row.last_error,
    createdAt: row.created_at,
    updatedAt: row.updated_at,
  };
}

export function createRequestsRepository(db: Database): RequestsRepository {
  return {
    async insert(request) {
      const signer = request.signer.toLowerCase();
      try {
        const row = await db
          .insertInto("relay_requests")
          .values({
            signer,
            forwarder_nonce: request.forwarderNonce.toString(),
            target: request.target.toLowerCase(),
            gas: request.gas,
            deadline: request.deadline,
            data: Buffer.from(hexToBytes(request.data)),
            signature: Buffer.from(hexToBytes(request.signature)),
            policy_id: request.policyId,
            reserved_wei: request.reservedWei.toString(),
          })
          .returningAll()
          .executeTakeFirstOrThrow();
        return toRelayRequest(row);
      } catch (error) {
        if (isSignerNonceViolation(error)) {
          throw new DuplicateRequestError(
            signer as Address,
            request.forwarderNonce,
          );
        }
        throw error;
      }
    },

    async getById(id) {
      const row = await db
        .selectFrom("relay_requests")
        .selectAll()
        .where("id", "=", id)
        .executeTakeFirst();
      return row === undefined ? null : toRelayRequest(row);
    },

    async getBySignerNonce(signer, forwarderNonce) {
      const row = await db
        .selectFrom("relay_requests")
        .selectAll()
        .where("signer", "=", signer.toLowerCase())
        .where("forwarder_nonce", "=", forwarderNonce.toString())
        .executeTakeFirst();
      return row === undefined ? null : toRelayRequest(row);
    },
  };
}
