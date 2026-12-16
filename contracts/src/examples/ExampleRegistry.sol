// SPDX-License-Identifier: MIT
pragma solidity 0.8.31;

import {ERC2771Context} from "@openzeppelin/contracts/metatx/ERC2771Context.sol";

/// @title ExampleRegistry
/// @notice Minimal gasless target: every account stores one message under its own address. Used by integration
/// tests and the demo dApp; the relayer core has no dependency on it.
/// @dev Resolves the caller with `_msgSender()` only, so a request relayed by the trusted forwarder is attributed
/// to the signer and not to the relayer that pays the gas.
contract ExampleRegistry is ERC2771Context {
    /// @notice Maximum message length in bytes, which bounds the storage cost of one call.
    uint256 public constant MAX_MESSAGE_LENGTH = 280;

    mapping(address account => string message) private _messages;

    /// @notice Emitted when `account` sets its message.
    event MessageSet(address indexed account, string message);

    /// @notice The message is empty.
    error EmptyMessage();

    /// @notice The message is longer than `MAX_MESSAGE_LENGTH` bytes.
    error MessageTooLong(uint256 length, uint256 maxLength);

    /// @param trustedForwarder_ Forwarder whose appended sender this contract trusts.
    constructor(address trustedForwarder_) ERC2771Context(trustedForwarder_) {}

    /// @notice Stores `message` for the caller, replacing any previous one.
    /// @param message New message, between 1 and `MAX_MESSAGE_LENGTH` bytes.
    function setMessage(string calldata message) external {
        uint256 length = bytes(message).length;
        if (length == 0) revert EmptyMessage();
        if (length > MAX_MESSAGE_LENGTH) revert MessageTooLong(length, MAX_MESSAGE_LENGTH);

        address account = _msgSender();
        _messages[account] = message;
        emit MessageSet(account, message);
    }

    /// @notice Returns the message stored for `account`, or an empty string if it never set one.
    function messageOf(address account) external view returns (string memory) {
        return _messages[account];
    }
}
