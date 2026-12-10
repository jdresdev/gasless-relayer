// SPDX-License-Identifier: MIT
pragma solidity 0.8.31;

import {ERC2771Context} from "@openzeppelin/contracts/metatx/ERC2771Context.sol";

/// @notice Test target that records the ERC-2771 sender of its last call.
contract ERC2771RecipientMock is ERC2771Context {
    address public lastSender;
    uint256 public lastNumber;

    /// @param trustedForwarder_ Forwarder whose appended sender this contract trusts.
    constructor(address trustedForwarder_) ERC2771Context(trustedForwarder_) {}

    /// @notice Stores `number` together with the original signer resolved by `_msgSender()`.
    function record(uint256 number) external {
        lastSender = _msgSender();
        lastNumber = number;
    }
}
