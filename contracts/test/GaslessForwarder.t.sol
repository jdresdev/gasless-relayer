// SPDX-License-Identifier: MIT
pragma solidity 0.8.31;

import {Test} from "forge-std/Test.sol";
import {GaslessForwarder} from "src/GaslessForwarder.sol";

contract GaslessForwarderTest is Test {
    GaslessForwarder internal forwarder;

    /// @notice Deploys a fresh forwarder for every test.
    function setUp() public {
        forwarder = new GaslessForwarder();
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
}
