// SPDX-License-Identifier: MIT
pragma solidity 0.8.31;

import {Test} from "forge-std/Test.sol";
import {Deploy} from "script/Deploy.s.sol";
import {GaslessForwarder} from "src/GaslessForwarder.sol";
import {ExampleRegistry} from "src/examples/ExampleRegistry.sol";

contract DeployTest is Test {
    /// @notice The script deploys a registry that trusts the forwarder it deployed.
    function test_Run_WiresRegistryToForwarder() public {
        (GaslessForwarder forwarder, ExampleRegistry registry) = new Deploy().run();

        assertGt(address(forwarder).code.length, 0);
        assertGt(address(registry).code.length, 0);
        assertEq(registry.trustedForwarder(), address(forwarder));
        assertTrue(registry.isTrustedForwarder(address(forwarder)));
    }
}
