// SPDX-License-Identifier: MIT
pragma solidity 0.8.31;

import {Script, console} from "forge-std/Script.sol";
import {GaslessForwarder} from "src/GaslessForwarder.sol";
import {ExampleRegistry} from "src/examples/ExampleRegistry.sol";

/// @notice Deploys `GaslessForwarder` and an `ExampleRegistry` that trusts it.
/// @dev The deployer key is never read here: pass it to `forge script` with `--account` (keystore) or
/// `--private-key`. See the contracts section of the root README.
contract Deploy is Script {
    /// @return forwarder The deployed forwarder.
    /// @return registry The deployed example target, trusting `forwarder`.
    function run() external returns (GaslessForwarder forwarder, ExampleRegistry registry) {
        vm.startBroadcast();
        forwarder = new GaslessForwarder();
        registry = new ExampleRegistry(address(forwarder));
        vm.stopBroadcast();

        console.log("GaslessForwarder:", address(forwarder));
        console.log("ExampleRegistry:", address(registry));
    }
}
