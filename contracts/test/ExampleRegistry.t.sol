// SPDX-License-Identifier: MIT
pragma solidity 0.8.31;

import {ERC2771Forwarder} from "@openzeppelin/contracts/metatx/ERC2771Forwarder.sol";
import {GaslessForwarder} from "src/GaslessForwarder.sol";
import {ExampleRegistry} from "src/examples/ExampleRegistry.sol";
import {ForwardRequestSigner} from "test/utils/ForwardRequestSigner.sol";

contract ExampleRegistryTest is ForwardRequestSigner {
    uint256 internal constant GAS = 200_000;

    GaslessForwarder internal forwarder;
    ExampleRegistry internal registry;

    address internal relayer = makeAddr("relayer");
    address internal user;
    uint256 internal userKey;

    /// @notice Deploys a fresh forwarder and a registry that trusts it for every test.
    function setUp() public {
        forwarder = new GaslessForwarder();
        registry = new ExampleRegistry(address(forwarder));
        (user, userKey) = makeAddrAndKey("user");
    }

    /// @notice A direct call stores the message under the caller and emits the event.
    function test_SetMessage_DirectCall() public {
        address caller = makeAddr("caller");

        vm.expectEmit(address(registry));
        emit ExampleRegistry.MessageSet(caller, "hello");
        vm.prank(caller);
        registry.setMessage("hello");

        assertEq(registry.messageOf(caller), "hello");
    }

    /// @notice A call relayed by the forwarder stores the message under the signer, not the relayer.
    function test_SetMessage_ViaForwarder() public {
        ERC2771Forwarder.ForwardRequestData memory request = _signedSetMessageRequest("gasless hello", userKey);

        vm.expectEmit(address(registry));
        emit ExampleRegistry.MessageSet(user, "gasless hello");
        vm.prank(relayer);
        forwarder.execute(request);

        assertEq(registry.messageOf(user), "gasless hello");
        assertEq(registry.messageOf(relayer), "");
    }

    /// @notice A new message replaces the previous one.
    function test_SetMessage_Overwrites() public {
        vm.startPrank(user);
        registry.setMessage("first");
        registry.setMessage("second");
        vm.stopPrank();

        assertEq(registry.messageOf(user), "second");
    }

    /// @notice An account that never set a message reads as empty.
    function test_MessageOf_UnsetIsEmpty() public view {
        assertEq(registry.messageOf(user), "");
    }

    /// @notice A message of exactly `MAX_MESSAGE_LENGTH` bytes is accepted.
    function test_SetMessage_MaxLength() public {
        string memory message = string(new bytes(registry.MAX_MESSAGE_LENGTH()));
        for (uint256 i; i < bytes(message).length; ++i) {
            bytes(message)[i] = "a";
        }

        vm.prank(user);
        registry.setMessage(message);

        assertEq(registry.messageOf(user), message);
    }

    /// @notice An empty message is rejected.
    function test_RevertWhen_MessageEmpty() public {
        vm.expectRevert(ExampleRegistry.EmptyMessage.selector);
        vm.prank(user);
        registry.setMessage("");
    }

    /// @notice A message longer than `MAX_MESSAGE_LENGTH` bytes is rejected.
    function test_RevertWhen_MessageTooLong() public {
        uint256 max = registry.MAX_MESSAGE_LENGTH();
        bytes memory raw = new bytes(max + 1);
        for (uint256 i; i < raw.length; ++i) {
            raw[i] = "a";
        }

        vm.expectRevert(abi.encodeWithSelector(ExampleRegistry.MessageTooLong.selector, max + 1, max));
        vm.prank(user);
        registry.setMessage(string(raw));
    }

    /// @notice Appending a victim's address to a direct call does not spoof the sender: only the trusted forwarder
    /// is allowed to supply it.
    function test_SetMessage_DirectCallCannotSpoofSender() public {
        address attacker = makeAddr("attacker");
        bytes memory data = abi.encodePacked(abi.encodeCall(ExampleRegistry.setMessage, ("spoofed")), user);

        vm.prank(attacker);
        (bool ok,) = address(registry).call(data);

        assertTrue(ok);
        assertEq(registry.messageOf(attacker), "spoofed");
        assertEq(registry.messageOf(user), "");
    }

    /// @notice Builds a request from `user` calling `setMessage(message)` on the registry, signed with `key`.
    function _signedSetMessageRequest(string memory message, uint256 key)
        internal
        view
        returns (ERC2771Forwarder.ForwardRequestData memory)
    {
        ERC2771Forwarder.ForwardRequestData memory request = _buildRequest(
            user,
            address(registry),
            0,
            GAS,
            uint48(block.timestamp + 1 hours),
            abi.encodeCall(ExampleRegistry.setMessage, (message))
        );
        return _signRequest(forwarder, request, key);
    }
}
