// SPDX-License-Identifier: MIT
pragma solidity 0.8.31;

import {ERC2771Forwarder} from "@openzeppelin/contracts/metatx/ERC2771Forwarder.sol";
import {Test} from "forge-std/Test.sol";

/// @notice Builds and signs EIP-712 `ForwardRequest`s the same way off-chain signers (wallet, relayer) do.
abstract contract ForwardRequestSigner is Test {
    /// @notice Builds an unsigned request; `signature` is filled in by `_signRequest`.
    function _buildRequest(address from, address to, uint256 value, uint256 gas, uint48 deadline, bytes memory data)
        internal
        pure
        returns (ERC2771Forwarder.ForwardRequestData memory request)
    {
        request = ERC2771Forwarder.ForwardRequestData({
            from: from, to: to, value: value, gas: gas, deadline: deadline, data: data, signature: ""
        });
    }

    bytes32 private constant _DOMAIN_TYPEHASH =
        keccak256("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)");

    bytes32 private constant _FORWARD_REQUEST_TYPEHASH = keccak256(
        "ForwardRequest(address from,address to,uint256 value,uint256 gas,uint256 nonce,uint48 deadline,bytes data)"
    );

    /// @notice EIP-712 domain separator of `forwarder`, rebuilt from its ERC-5267 `eip712Domain()`.
    function _domainSeparator(ERC2771Forwarder forwarder) internal view returns (bytes32) {
        (, string memory name, string memory version, uint256 chainId, address verifyingContract,,) =
            forwarder.eip712Domain();
        return keccak256(
            abi.encode(_DOMAIN_TYPEHASH, keccak256(bytes(name)), keccak256(bytes(version)), chainId, verifyingContract)
        );
    }

    /// @notice EIP-712 struct hash of `request` for the given signer `nonce`.
    function _structHash(ERC2771Forwarder.ForwardRequestData memory request, uint256 nonce)
        internal
        pure
        returns (bytes32)
    {
        return keccak256(
            abi.encode(
                _FORWARD_REQUEST_TYPEHASH,
                request.from,
                request.to,
                request.value,
                request.gas,
                nonce,
                request.deadline,
                keccak256(request.data)
            )
        );
    }

    /// @notice Final EIP-712 digest that the signer's key signs.
    function _digest(ERC2771Forwarder forwarder, ERC2771Forwarder.ForwardRequestData memory request, uint256 nonce)
        internal
        view
        returns (bytes32)
    {
        return keccak256(abi.encodePacked("\x19\x01", _domainSeparator(forwarder), _structHash(request, nonce)));
    }

    /// @notice Signs `request` with `privateKey` using the signer's current forwarder nonce.
    function _signRequest(
        ERC2771Forwarder forwarder,
        ERC2771Forwarder.ForwardRequestData memory request,
        uint256 privateKey
    ) internal view returns (ERC2771Forwarder.ForwardRequestData memory) {
        bytes32 digest = _digest(forwarder, request, forwarder.nonces(request.from));
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(privateKey, digest);
        request.signature = abi.encodePacked(r, s, v);
        return request;
    }
}
