import type { Address, Hex } from "viem";
import { afterAll, beforeAll, beforeEach, describe, expect, it } from "vitest";
import {
  createRequestsRepository,
  DuplicateRequestError,
  type NewRelayRequest,
  type RequestsRepository,
} from "../src/requests-repository.js";
import { startTestDatabase, type TestDatabase } from "./support/database.js";

const SIGNER: Address = "0x00000000000000000000000000000000000000a1";
const OTHER_SIGNER: Address = "0x00000000000000000000000000000000000000a2";
const TARGET: Address = "0x1111111111111111111111111111111111111111";
const SIGNATURE: Hex = `0x${"ab".repeat(64)}1b`;
/** Largest uint256: the widest forwarder nonce or amount the schema must hold. */
const MAX_UINT256 = 2n ** 256n - 1n;
/** Largest uint48: the widest deadline. */
const MAX_UINT48 = 2 ** 48 - 1;

describe("requests repository", () => {
  let database: TestDatabase;
  let repository: RequestsRepository;
  let policyId: number;

  beforeAll(async () => {
    database = await startTestDatabase();
    repository = createRequestsRepository(database.db);
  });

  afterAll(async () => {
    await database.stop();
  });

  beforeEach(async () => {
    await database.db.deleteFrom("relay_requests").execute();
    await database.db.deleteFrom("sponsorship_policies").execute();
    const policy = await database.db
      .insertInto("sponsorship_policies")
      .values({
        target: TARGET,
        max_gas: 500_000,
        signer_budget_wei: "1000000000000000000",
        target_budget_wei: "1000000000000000000",
      })
      .returning("id")
      .executeTakeFirstOrThrow();
    policyId = Number(policy.id);
  });

  function newRequest(
    overrides: Partial<NewRelayRequest> = {},
  ): NewRelayRequest {
    return {
      signer: SIGNER,
      forwarderNonce: 0n,
      target: TARGET,
      gas: 100_000n,
      deadline: 4_102_444_800,
      data: "0xa9059cbb",
      signature: SIGNATURE,
      policyId,
      reservedWei: 21_000_000_000_000n,
      ...overrides,
    };
  }

  describe("insert", () => {
    it("stores the request with its defaults and returns it", async () => {
      const stored = await repository.insert(newRequest());

      expect(stored).toMatchObject({
        signer: SIGNER,
        forwarderNonce: 0n,
        target: TARGET,
        value: 0n,
        gas: 100_000n,
        deadline: 4_102_444_800,
        data: "0xa9059cbb",
        signature: SIGNATURE,
        policyId,
        reservedWei: 21_000_000_000_000n,
        status: "QUEUED",
        lastError: null,
      });
      expect(stored.id).toMatch(/^[0-9a-f-]{36}$/);
      expect(stored.createdAt).toBeInstanceOf(Date);
    });

    it("round-trips the widest values the schema allows", async () => {
      const stored = await repository.insert(
        newRequest({
          forwarderNonce: MAX_UINT256,
          reservedWei: MAX_UINT256,
          deadline: MAX_UINT48,
          gas: 2n ** 62n,
        }),
      );

      expect(stored.forwarderNonce).toBe(MAX_UINT256);
      expect(stored.reservedWei).toBe(MAX_UINT256);
      expect(stored.deadline).toBe(MAX_UINT48);
      expect(stored.gas).toBe(2n ** 62n);
    });

    it("keeps empty and long calldata byte for byte", async () => {
      const long: Hex = `0x${"0123456789abcdef".repeat(512)}`;

      const empty = await repository.insert(
        newRequest({ forwarderNonce: 1n, data: "0x" }),
      );
      const big = await repository.insert(
        newRequest({ forwarderNonce: 2n, data: long }),
      );

      expect(empty.data).toBe("0x");
      expect(big.data).toBe(long);
    });

    it("stores addresses in lowercase", async () => {
      const stored = await repository.insert(
        newRequest({
          signer: "0x00000000000000000000000000000000000000A1",
          target: "0x111111111111111111111111111111111111AAaa",
        }),
      );

      expect(stored.signer).toBe(SIGNER);
      expect(stored.target).toBe("0x111111111111111111111111111111111111aaaa");
    });

    it("rejects a second request with the same signer and forwarder nonce", async () => {
      const first = await repository.insert(newRequest({ forwarderNonce: 7n }));

      const second = repository.insert(
        newRequest({ forwarderNonce: 7n, gas: 200_000n }),
      );

      await expect(second).rejects.toBeInstanceOf(DuplicateRequestError);
      await expect(second).rejects.toMatchObject({
        signer: SIGNER,
        forwarderNonce: 7n,
      });
      expect(await repository.getById(first.id)).toEqual(first);
    });

    it("treats the signer's case as the same signer when detecting duplicates", async () => {
      await repository.insert(newRequest({ forwarderNonce: 7n }));

      await expect(
        repository.insert(
          newRequest({
            forwarderNonce: 7n,
            signer: "0x00000000000000000000000000000000000000A1",
          }),
        ),
      ).rejects.toBeInstanceOf(DuplicateRequestError);
    });

    it("accepts the same nonce for another signer and another nonce for the same signer", async () => {
      await repository.insert(newRequest({ forwarderNonce: 7n }));

      await expect(
        repository.insert(
          newRequest({ forwarderNonce: 7n, signer: OTHER_SIGNER }),
        ),
      ).resolves.toBeDefined();
      await expect(
        repository.insert(newRequest({ forwarderNonce: 8n })),
      ).resolves.toBeDefined();
    });

    it("does not mistake an unknown policy for a duplicate", async () => {
      const failure = repository.insert(
        newRequest({ policyId: policyId + 1000 }),
      );

      await expect(failure).rejects.not.toBeInstanceOf(DuplicateRequestError);
      await expect(failure).rejects.toThrow();
    });
  });

  describe("getById", () => {
    it("returns the stored request", async () => {
      const stored = await repository.insert(newRequest());

      expect(await repository.getById(stored.id)).toEqual(stored);
    });

    it("returns null when no request has that id", async () => {
      expect(
        await repository.getById("00000000-0000-4000-8000-000000000000"),
      ).toBeNull();
    });
  });

  describe("getBySignerNonce", () => {
    it("returns the request of that signer and nonce", async () => {
      await repository.insert(newRequest({ forwarderNonce: 3n }));
      const wanted = await repository.insert(
        newRequest({ forwarderNonce: 4n }),
      );

      expect(await repository.getBySignerNonce(SIGNER, 4n)).toEqual(wanted);
    });

    it("finds it whatever the case of the signer address", async () => {
      const stored = await repository.insert(
        newRequest({ forwarderNonce: 3n }),
      );

      expect(
        await repository.getBySignerNonce(
          "0x00000000000000000000000000000000000000A1",
          3n,
        ),
      ).toEqual(stored);
    });

    it("returns null for another nonce or another signer", async () => {
      await repository.insert(newRequest({ forwarderNonce: 3n }));

      expect(await repository.getBySignerNonce(SIGNER, 4n)).toBeNull();
      expect(await repository.getBySignerNonce(OTHER_SIGNER, 3n)).toBeNull();
    });

    it("finds a nonce wider than a JavaScript number", async () => {
      const stored = await repository.insert(
        newRequest({ forwarderNonce: MAX_UINT256 }),
      );

      expect(await repository.getBySignerNonce(SIGNER, MAX_UINT256)).toEqual(
        stored,
      );
    });
  });
});
