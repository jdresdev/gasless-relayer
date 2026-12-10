// SPDX-License-Identifier: MIT
pragma solidity 0.8.31;

import {ERC2771Forwarder} from "@openzeppelin/contracts/metatx/ERC2771Forwarder.sol";

/// @title GaslessForwarder
/// @notice ERC-2771 forwarder trusted by gasless targets. Verifies EIP-712 signed `ForwardRequest`s, enforces
/// sequential per-signer nonces and deadlines, and appends the signer to the calldata of the target call.
/// @dev All logic is inherited from OpenZeppelin's `ERC2771Forwarder`. This contract only fixes the EIP-712
/// domain (`name = "GaslessForwarder"`, `version = "1"`) that every signer and the relayer must use.
contract GaslessForwarder is ERC2771Forwarder {
    /// @notice Deploys the forwarder with the `GaslessForwarder` EIP-712 domain name.
    constructor() ERC2771Forwarder("GaslessForwarder") {}
}
