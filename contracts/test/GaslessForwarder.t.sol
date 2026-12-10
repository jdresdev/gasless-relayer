// SPDX-License-Identifier: MIT
pragma solidity 0.8.31;

import {ERC2771Forwarder} from "@openzeppelin/contracts/metatx/ERC2771Forwarder.sol";
import {GaslessForwarder} from "src/GaslessForwarder.sol";
import {ERC2771RecipientMock} from "test/mocks/ERC2771RecipientMock.sol";
import {ForwardRequestSigner} from "test/utils/ForwardRequestSigner.sol";

contract GaslessForwarderTest is ForwardRequestSigner {
    uint256 internal constant GAS = 100_000;

    GaslessForwarder internal forwarder;
    ERC2771RecipientMock internal target;

    address internal relayer = makeAddr("relayer");
    address internal user;
    uint256 internal userKey;

    /// @notice Deploys a fresh forwarder and a target that trusts it for every test.
    function setUp() public {
        forwarder = new GaslessForwarder();
        target = new ERC2771RecipientMock(address(forwarder));
        (user, userKey) = makeAddrAndKey("user");
    }

    /// @notice The EIP-712 domain matches what off-chain signers are configured with.
    function test_Eip712Domain() public view {
        (, string memory name, string memory version, uint256 chainId, address verifyingContract,,) =
            forwarder.eip712Domain();

        assertEq(name, "GaslessForwarder");
        assertEq(version, "1");
        assertEq(chainId, block.chainid);
        assertEq(verifyingContract, address(forwarder));
    }

    /// @notice A request signed by `from` executes as `from`, consumes the nonce and emits the event.
    function test_Execute_ValidRequest() public {
        ERC2771Forwarder.ForwardRequestData memory request = _signedRecordRequest(address(target), 42, userKey);
        assertTrue(forwarder.verify(request));

        vm.expectEmit(address(forwarder));
        emit ERC2771Forwarder.ExecutedForwardRequest(user, 0, true);
        vm.prank(relayer);
        forwarder.execute(request);

        assertEq(target.lastSender(), user);
        assertEq(target.lastNumber(), 42);
        assertEq(forwarder.nonces(user), 1);
    }

    /// @notice A request for `user` signed by another key is rejected.
    function test_RevertWhen_SignedByAnotherKey() public {
        (address attacker, uint256 attackerKey) = makeAddrAndKey("attacker");
        ERC2771Forwarder.ForwardRequestData memory request = _signedRecordRequest(address(target), 42, attackerKey);

        vm.expectRevert(abi.encodeWithSelector(ERC2771Forwarder.ERC2771ForwarderInvalidSigner.selector, attacker, user));
        vm.prank(relayer);
        forwarder.execute(request);
    }

    /// @notice A request is rejected once its deadline has passed.
    function test_RevertWhen_DeadlineExpired() public {
        ERC2771Forwarder.ForwardRequestData memory request = _signedRecordRequest(address(target), 42, userKey);
        vm.warp(uint256(request.deadline) + 1);

        vm.expectRevert(
            abi.encodeWithSelector(ERC2771Forwarder.ERC2771ForwarderExpiredRequest.selector, request.deadline)
        );
        vm.prank(relayer);
        forwarder.execute(request);
    }

    /// @notice Re-submitting an executed request fails: the nonce moved, so the signature recovers another address.
    function test_RevertWhen_NonceReplayed() public {
        ERC2771Forwarder.ForwardRequestData memory request = _signedRecordRequest(address(target), 42, userKey);
        vm.prank(relayer);
        forwarder.execute(request);

        vm.expectPartialRevert(ERC2771Forwarder.ERC2771ForwarderInvalidSigner.selector);
        vm.prank(relayer);
        forwarder.execute(request);
    }

    /// @notice Calls to a target that does not trust this forwarder are rejected.
    function test_RevertWhen_TargetDoesNotTrustForwarder() public {
        ERC2771RecipientMock untrusting = new ERC2771RecipientMock(makeAddr("otherForwarder"));
        ERC2771Forwarder.ForwardRequestData memory request = _signedRecordRequest(address(untrusting), 42, userKey);

        vm.expectRevert(
            abi.encodeWithSelector(
                ERC2771Forwarder.ERC2771UntrustfulTarget.selector, address(untrusting), address(forwarder)
            )
        );
        vm.prank(relayer);
        forwarder.execute(request);
    }

    /// @notice `msg.value` must equal the signed `value`.
    function test_RevertWhen_ValueMismatch() public {
        ERC2771Forwarder.ForwardRequestData memory request = _buildRequest(
            user, address(target), 1 ether, GAS, _deadline(), abi.encodeCall(ERC2771RecipientMock.record, (42))
        );
        request = _signRequest(forwarder, request, userKey);

        vm.expectRevert(abi.encodeWithSelector(ERC2771Forwarder.ERC2771ForwarderMismatchedValue.selector, 1 ether, 0));
        vm.prank(relayer);
        forwarder.execute(request);
    }

    /// @notice Builds a request from `user` calling `record(number)` on `to`, signed with `key`.
    function _signedRecordRequest(address to, uint256 number, uint256 key)
        internal
        view
        returns (ERC2771Forwarder.ForwardRequestData memory)
    {
        ERC2771Forwarder.ForwardRequestData memory request =
            _buildRequest(user, to, 0, GAS, _deadline(), abi.encodeCall(ERC2771RecipientMock.record, (number)));
        return _signRequest(forwarder, request, key);
    }

    /// @notice Deadline one hour from now.
    function _deadline() internal view returns (uint48) {
        return uint48(block.timestamp + 1 hours);
    }
}
