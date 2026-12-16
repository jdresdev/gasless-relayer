// Code generated via abigen V2 - DO NOT EDIT.
// This file is a generated binding and any manual changes will be lost.

package forwarder

import (
	"bytes"
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind/v2"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

// Reference imports to suppress errors if they are not otherwise used.
var (
	_ = bytes.Equal
	_ = errors.New
	_ = big.NewInt
	_ = common.Big1
	_ = types.BloomLookup
	_ = abi.ConvertType
)

// ERC2771ForwarderForwardRequestData is an auto generated low-level Go binding around an user-defined struct.
type ERC2771ForwarderForwardRequestData struct {
	From      common.Address
	To        common.Address
	Value     *big.Int
	Gas       *big.Int
	Deadline  *big.Int
	Data      []byte
	Signature []byte
}

// GaslessForwarderMetaData contains all meta data concerning the GaslessForwarder contract.
var GaslessForwarderMetaData = bind.MetaData{
	ABI: "[{\"type\":\"constructor\",\"inputs\":[],\"stateMutability\":\"nonpayable\"},{\"type\":\"function\",\"name\":\"eip712Domain\",\"inputs\":[],\"outputs\":[{\"name\":\"fields\",\"type\":\"bytes1\",\"internalType\":\"bytes1\"},{\"name\":\"name\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"version\",\"type\":\"string\",\"internalType\":\"string\"},{\"name\":\"chainId\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"verifyingContract\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"salt\",\"type\":\"bytes32\",\"internalType\":\"bytes32\"},{\"name\":\"extensions\",\"type\":\"uint256[]\",\"internalType\":\"uint256[]\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"execute\",\"inputs\":[{\"name\":\"request\",\"type\":\"tuple\",\"internalType\":\"structERC2771Forwarder.ForwardRequestData\",\"components\":[{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"gas\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"deadline\",\"type\":\"uint48\",\"internalType\":\"uint48\"},{\"name\":\"data\",\"type\":\"bytes\",\"internalType\":\"bytes\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}]}],\"outputs\":[],\"stateMutability\":\"payable\"},{\"type\":\"function\",\"name\":\"executeBatch\",\"inputs\":[{\"name\":\"requests\",\"type\":\"tuple[]\",\"internalType\":\"structERC2771Forwarder.ForwardRequestData[]\",\"components\":[{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"gas\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"deadline\",\"type\":\"uint48\",\"internalType\":\"uint48\"},{\"name\":\"data\",\"type\":\"bytes\",\"internalType\":\"bytes\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}]},{\"name\":\"refundReceiver\",\"type\":\"address\",\"internalType\":\"addresspayable\"}],\"outputs\":[],\"stateMutability\":\"payable\"},{\"type\":\"function\",\"name\":\"nonces\",\"inputs\":[{\"name\":\"owner\",\"type\":\"address\",\"internalType\":\"address\"}],\"outputs\":[{\"name\":\"\",\"type\":\"uint256\",\"internalType\":\"uint256\"}],\"stateMutability\":\"view\"},{\"type\":\"function\",\"name\":\"verify\",\"inputs\":[{\"name\":\"request\",\"type\":\"tuple\",\"internalType\":\"structERC2771Forwarder.ForwardRequestData\",\"components\":[{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"to\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"value\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"gas\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"deadline\",\"type\":\"uint48\",\"internalType\":\"uint48\"},{\"name\":\"data\",\"type\":\"bytes\",\"internalType\":\"bytes\"},{\"name\":\"signature\",\"type\":\"bytes\",\"internalType\":\"bytes\"}]}],\"outputs\":[{\"name\":\"\",\"type\":\"bool\",\"internalType\":\"bool\"}],\"stateMutability\":\"view\"},{\"type\":\"event\",\"name\":\"EIP712DomainChanged\",\"inputs\":[],\"anonymous\":false},{\"type\":\"event\",\"name\":\"ExecutedForwardRequest\",\"inputs\":[{\"name\":\"signer\",\"type\":\"address\",\"indexed\":true,\"internalType\":\"address\"},{\"name\":\"nonce\",\"type\":\"uint256\",\"indexed\":false,\"internalType\":\"uint256\"},{\"name\":\"success\",\"type\":\"bool\",\"indexed\":false,\"internalType\":\"bool\"}],\"anonymous\":false},{\"type\":\"error\",\"name\":\"ERC2771ForwarderExpiredRequest\",\"inputs\":[{\"name\":\"deadline\",\"type\":\"uint48\",\"internalType\":\"uint48\"}]},{\"type\":\"error\",\"name\":\"ERC2771ForwarderInvalidSigner\",\"inputs\":[{\"name\":\"signer\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"from\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"ERC2771ForwarderMismatchedValue\",\"inputs\":[{\"name\":\"requestedValue\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"msgValue\",\"type\":\"uint256\",\"internalType\":\"uint256\"}]},{\"type\":\"error\",\"name\":\"ERC2771ForwarderNoRefundReceiver\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"ERC2771UntrustfulTarget\",\"inputs\":[{\"name\":\"target\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"forwarder\",\"type\":\"address\",\"internalType\":\"address\"}]},{\"type\":\"error\",\"name\":\"FailedCall\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"InsufficientBalance\",\"inputs\":[{\"name\":\"balance\",\"type\":\"uint256\",\"internalType\":\"uint256\"},{\"name\":\"needed\",\"type\":\"uint256\",\"internalType\":\"uint256\"}]},{\"type\":\"error\",\"name\":\"InvalidAccountNonce\",\"inputs\":[{\"name\":\"account\",\"type\":\"address\",\"internalType\":\"address\"},{\"name\":\"currentNonce\",\"type\":\"uint256\",\"internalType\":\"uint256\"}]},{\"type\":\"error\",\"name\":\"InvalidShortString\",\"inputs\":[]},{\"type\":\"error\",\"name\":\"StringTooLong\",\"inputs\":[{\"name\":\"str\",\"type\":\"string\",\"internalType\":\"string\"}]}]",
	ID:  "GaslessForwarder",
}

// GaslessForwarder is an auto generated Go binding around an Ethereum contract.
type GaslessForwarder struct {
	abi abi.ABI
}

// GetABI returns the ABI associated with this contract binding.
func (c *GaslessForwarder) GetABI() abi.ABI {
	return c.abi
}

// NewGaslessForwarder creates a new instance of GaslessForwarder.
func NewGaslessForwarder() *GaslessForwarder {
	parsed, err := GaslessForwarderMetaData.ParseABI()
	if err != nil {
		panic(errors.New("invalid ABI: " + err.Error()))
	}
	return &GaslessForwarder{abi: *parsed}
}

// Instance creates a wrapper for a deployed contract instance at the given address.
// Use this to create the instance object passed to abigen v2 library functions Call, Transact, etc.
func (c *GaslessForwarder) Instance(backend bind.ContractBackend, addr common.Address) *bind.BoundContract {
	return bind.NewBoundContract(addr, c.abi, backend, backend, backend)
}

// PackEip712Domain is the Go binding used to pack the parameters required for calling
// the contract method with ID 0x84b0196e.  This method will panic if any
// invalid/nil inputs are passed.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (gaslessForwarder *GaslessForwarder) PackEip712Domain() []byte {
	enc, err := gaslessForwarder.abi.Pack("eip712Domain")
	if err != nil {
		panic(err)
	}
	return enc
}

// TryPackEip712Domain is the Go binding used to pack the parameters required for calling
// the contract method with ID 0x84b0196e.  This method will return an error
// if any inputs are invalid/nil.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (gaslessForwarder *GaslessForwarder) TryPackEip712Domain() ([]byte, error) {
	return gaslessForwarder.abi.Pack("eip712Domain")
}

// Eip712DomainOutput serves as a container for the return parameters of contract
// method Eip712Domain.
type Eip712DomainOutput struct {
	Fields            [1]byte
	Name              string
	Version           string
	ChainId           *big.Int
	VerifyingContract common.Address
	Salt              [32]byte
	Extensions        []*big.Int
}

// UnpackEip712Domain is the Go binding that unpacks the parameters returned
// from invoking the contract method with ID 0x84b0196e.
//
// Solidity: function eip712Domain() view returns(bytes1 fields, string name, string version, uint256 chainId, address verifyingContract, bytes32 salt, uint256[] extensions)
func (gaslessForwarder *GaslessForwarder) UnpackEip712Domain(data []byte) (Eip712DomainOutput, error) {
	out, err := gaslessForwarder.abi.Unpack("eip712Domain", data)
	outstruct := new(Eip712DomainOutput)
	if err != nil {
		return *outstruct, err
	}
	outstruct.Fields = *abi.ConvertType(out[0], new([1]byte)).(*[1]byte)
	outstruct.Name = *abi.ConvertType(out[1], new(string)).(*string)
	outstruct.Version = *abi.ConvertType(out[2], new(string)).(*string)
	outstruct.ChainId = abi.ConvertType(out[3], new(big.Int)).(*big.Int)
	outstruct.VerifyingContract = *abi.ConvertType(out[4], new(common.Address)).(*common.Address)
	outstruct.Salt = *abi.ConvertType(out[5], new([32]byte)).(*[32]byte)
	outstruct.Extensions = *abi.ConvertType(out[6], new([]*big.Int)).(*[]*big.Int)
	return *outstruct, nil
}

// PackExecute is the Go binding used to pack the parameters required for calling
// the contract method with ID 0xdf905caf.  This method will panic if any
// invalid/nil inputs are passed.
//
// Solidity: function execute((address,address,uint256,uint256,uint48,bytes,bytes) request) payable returns()
func (gaslessForwarder *GaslessForwarder) PackExecute(request ERC2771ForwarderForwardRequestData) []byte {
	enc, err := gaslessForwarder.abi.Pack("execute", request)
	if err != nil {
		panic(err)
	}
	return enc
}

// TryPackExecute is the Go binding used to pack the parameters required for calling
// the contract method with ID 0xdf905caf.  This method will return an error
// if any inputs are invalid/nil.
//
// Solidity: function execute((address,address,uint256,uint256,uint48,bytes,bytes) request) payable returns()
func (gaslessForwarder *GaslessForwarder) TryPackExecute(request ERC2771ForwarderForwardRequestData) ([]byte, error) {
	return gaslessForwarder.abi.Pack("execute", request)
}

// PackExecuteBatch is the Go binding used to pack the parameters required for calling
// the contract method with ID 0xccf96b4a.  This method will panic if any
// invalid/nil inputs are passed.
//
// Solidity: function executeBatch((address,address,uint256,uint256,uint48,bytes,bytes)[] requests, address refundReceiver) payable returns()
func (gaslessForwarder *GaslessForwarder) PackExecuteBatch(requests []ERC2771ForwarderForwardRequestData, refundReceiver common.Address) []byte {
	enc, err := gaslessForwarder.abi.Pack("executeBatch", requests, refundReceiver)
	if err != nil {
		panic(err)
	}
	return enc
}

// TryPackExecuteBatch is the Go binding used to pack the parameters required for calling
// the contract method with ID 0xccf96b4a.  This method will return an error
// if any inputs are invalid/nil.
//
// Solidity: function executeBatch((address,address,uint256,uint256,uint48,bytes,bytes)[] requests, address refundReceiver) payable returns()
func (gaslessForwarder *GaslessForwarder) TryPackExecuteBatch(requests []ERC2771ForwarderForwardRequestData, refundReceiver common.Address) ([]byte, error) {
	return gaslessForwarder.abi.Pack("executeBatch", requests, refundReceiver)
}

// PackNonces is the Go binding used to pack the parameters required for calling
// the contract method with ID 0x7ecebe00.  This method will panic if any
// invalid/nil inputs are passed.
//
// Solidity: function nonces(address owner) view returns(uint256)
func (gaslessForwarder *GaslessForwarder) PackNonces(owner common.Address) []byte {
	enc, err := gaslessForwarder.abi.Pack("nonces", owner)
	if err != nil {
		panic(err)
	}
	return enc
}

// TryPackNonces is the Go binding used to pack the parameters required for calling
// the contract method with ID 0x7ecebe00.  This method will return an error
// if any inputs are invalid/nil.
//
// Solidity: function nonces(address owner) view returns(uint256)
func (gaslessForwarder *GaslessForwarder) TryPackNonces(owner common.Address) ([]byte, error) {
	return gaslessForwarder.abi.Pack("nonces", owner)
}

// UnpackNonces is the Go binding that unpacks the parameters returned
// from invoking the contract method with ID 0x7ecebe00.
//
// Solidity: function nonces(address owner) view returns(uint256)
func (gaslessForwarder *GaslessForwarder) UnpackNonces(data []byte) (*big.Int, error) {
	out, err := gaslessForwarder.abi.Unpack("nonces", data)
	if err != nil {
		return new(big.Int), err
	}
	out0 := abi.ConvertType(out[0], new(big.Int)).(*big.Int)
	return out0, nil
}

// PackVerify is the Go binding used to pack the parameters required for calling
// the contract method with ID 0x19d8d38c.  This method will panic if any
// invalid/nil inputs are passed.
//
// Solidity: function verify((address,address,uint256,uint256,uint48,bytes,bytes) request) view returns(bool)
func (gaslessForwarder *GaslessForwarder) PackVerify(request ERC2771ForwarderForwardRequestData) []byte {
	enc, err := gaslessForwarder.abi.Pack("verify", request)
	if err != nil {
		panic(err)
	}
	return enc
}

// TryPackVerify is the Go binding used to pack the parameters required for calling
// the contract method with ID 0x19d8d38c.  This method will return an error
// if any inputs are invalid/nil.
//
// Solidity: function verify((address,address,uint256,uint256,uint48,bytes,bytes) request) view returns(bool)
func (gaslessForwarder *GaslessForwarder) TryPackVerify(request ERC2771ForwarderForwardRequestData) ([]byte, error) {
	return gaslessForwarder.abi.Pack("verify", request)
}

// UnpackVerify is the Go binding that unpacks the parameters returned
// from invoking the contract method with ID 0x19d8d38c.
//
// Solidity: function verify((address,address,uint256,uint256,uint48,bytes,bytes) request) view returns(bool)
func (gaslessForwarder *GaslessForwarder) UnpackVerify(data []byte) (bool, error) {
	out, err := gaslessForwarder.abi.Unpack("verify", data)
	if err != nil {
		return *new(bool), err
	}
	out0 := *abi.ConvertType(out[0], new(bool)).(*bool)
	return out0, nil
}

// GaslessForwarderEIP712DomainChanged represents a EIP712DomainChanged event raised by the GaslessForwarder contract.
type GaslessForwarderEIP712DomainChanged struct {
	Raw *types.Log // Blockchain specific contextual infos
}

const GaslessForwarderEIP712DomainChangedEventName = "EIP712DomainChanged"

// ContractEventName returns the user-defined event name.
func (GaslessForwarderEIP712DomainChanged) ContractEventName() string {
	return GaslessForwarderEIP712DomainChangedEventName
}

// UnpackEIP712DomainChangedEvent is the Go binding that unpacks the event data emitted
// by contract.
//
// Solidity: event EIP712DomainChanged()
func (gaslessForwarder *GaslessForwarder) UnpackEIP712DomainChangedEvent(log *types.Log) (*GaslessForwarderEIP712DomainChanged, error) {
	event := "EIP712DomainChanged"
	if len(log.Topics) == 0 {
		return nil, bind.ErrNoEventSignature
	}
	if log.Topics[0] != gaslessForwarder.abi.Events[event].ID {
		return nil, bind.ErrEventSignatureMismatch
	}
	out := new(GaslessForwarderEIP712DomainChanged)
	if len(log.Data) > 0 {
		if err := gaslessForwarder.abi.UnpackIntoInterface(out, event, log.Data); err != nil {
			return nil, err
		}
	}
	var indexed abi.Arguments
	for _, arg := range gaslessForwarder.abi.Events[event].Inputs {
		if arg.Indexed {
			indexed = append(indexed, arg)
		}
	}
	if err := abi.ParseTopics(out, indexed, log.Topics[1:]); err != nil {
		return nil, err
	}
	out.Raw = log
	return out, nil
}

// GaslessForwarderExecutedForwardRequest represents a ExecutedForwardRequest event raised by the GaslessForwarder contract.
type GaslessForwarderExecutedForwardRequest struct {
	Signer  common.Address
	Nonce   *big.Int
	Success bool
	Raw     *types.Log // Blockchain specific contextual infos
}

const GaslessForwarderExecutedForwardRequestEventName = "ExecutedForwardRequest"

// ContractEventName returns the user-defined event name.
func (GaslessForwarderExecutedForwardRequest) ContractEventName() string {
	return GaslessForwarderExecutedForwardRequestEventName
}

// UnpackExecutedForwardRequestEvent is the Go binding that unpacks the event data emitted
// by contract.
//
// Solidity: event ExecutedForwardRequest(address indexed signer, uint256 nonce, bool success)
func (gaslessForwarder *GaslessForwarder) UnpackExecutedForwardRequestEvent(log *types.Log) (*GaslessForwarderExecutedForwardRequest, error) {
	event := "ExecutedForwardRequest"
	if len(log.Topics) == 0 {
		return nil, bind.ErrNoEventSignature
	}
	if log.Topics[0] != gaslessForwarder.abi.Events[event].ID {
		return nil, bind.ErrEventSignatureMismatch
	}
	out := new(GaslessForwarderExecutedForwardRequest)
	if len(log.Data) > 0 {
		if err := gaslessForwarder.abi.UnpackIntoInterface(out, event, log.Data); err != nil {
			return nil, err
		}
	}
	var indexed abi.Arguments
	for _, arg := range gaslessForwarder.abi.Events[event].Inputs {
		if arg.Indexed {
			indexed = append(indexed, arg)
		}
	}
	if err := abi.ParseTopics(out, indexed, log.Topics[1:]); err != nil {
		return nil, err
	}
	out.Raw = log
	return out, nil
}

// UnpackError attempts to decode the provided error data using user-defined
// error definitions.
func (gaslessForwarder *GaslessForwarder) UnpackError(raw []byte) (any, error) {
	if bytes.Equal(raw[:4], gaslessForwarder.abi.Errors["ERC2771ForwarderExpiredRequest"].ID.Bytes()[:4]) {
		return gaslessForwarder.UnpackERC2771ForwarderExpiredRequestError(raw[4:])
	}
	if bytes.Equal(raw[:4], gaslessForwarder.abi.Errors["ERC2771ForwarderInvalidSigner"].ID.Bytes()[:4]) {
		return gaslessForwarder.UnpackERC2771ForwarderInvalidSignerError(raw[4:])
	}
	if bytes.Equal(raw[:4], gaslessForwarder.abi.Errors["ERC2771ForwarderMismatchedValue"].ID.Bytes()[:4]) {
		return gaslessForwarder.UnpackERC2771ForwarderMismatchedValueError(raw[4:])
	}
	if bytes.Equal(raw[:4], gaslessForwarder.abi.Errors["ERC2771ForwarderNoRefundReceiver"].ID.Bytes()[:4]) {
		return gaslessForwarder.UnpackERC2771ForwarderNoRefundReceiverError(raw[4:])
	}
	if bytes.Equal(raw[:4], gaslessForwarder.abi.Errors["ERC2771UntrustfulTarget"].ID.Bytes()[:4]) {
		return gaslessForwarder.UnpackERC2771UntrustfulTargetError(raw[4:])
	}
	if bytes.Equal(raw[:4], gaslessForwarder.abi.Errors["FailedCall"].ID.Bytes()[:4]) {
		return gaslessForwarder.UnpackFailedCallError(raw[4:])
	}
	if bytes.Equal(raw[:4], gaslessForwarder.abi.Errors["InsufficientBalance"].ID.Bytes()[:4]) {
		return gaslessForwarder.UnpackInsufficientBalanceError(raw[4:])
	}
	if bytes.Equal(raw[:4], gaslessForwarder.abi.Errors["InvalidAccountNonce"].ID.Bytes()[:4]) {
		return gaslessForwarder.UnpackInvalidAccountNonceError(raw[4:])
	}
	if bytes.Equal(raw[:4], gaslessForwarder.abi.Errors["InvalidShortString"].ID.Bytes()[:4]) {
		return gaslessForwarder.UnpackInvalidShortStringError(raw[4:])
	}
	if bytes.Equal(raw[:4], gaslessForwarder.abi.Errors["StringTooLong"].ID.Bytes()[:4]) {
		return gaslessForwarder.UnpackStringTooLongError(raw[4:])
	}
	return nil, errors.New("Unknown error")
}

// GaslessForwarderERC2771ForwarderExpiredRequest represents a ERC2771ForwarderExpiredRequest error raised by the GaslessForwarder contract.
type GaslessForwarderERC2771ForwarderExpiredRequest struct {
	Deadline *big.Int
}

// ErrorID returns the hash of canonical representation of the error's signature.
//
// Solidity: error ERC2771ForwarderExpiredRequest(uint48 deadline)
func GaslessForwarderERC2771ForwarderExpiredRequestErrorID() common.Hash {
	return common.HexToHash("0x94eef58a33b817a1b65237e0f9d0e329b852d5ae15f050799b8441eae4390556")
}

// UnpackERC2771ForwarderExpiredRequestError is the Go binding used to decode the provided
// error data into the corresponding Go error struct.
//
// Solidity: error ERC2771ForwarderExpiredRequest(uint48 deadline)
func (gaslessForwarder *GaslessForwarder) UnpackERC2771ForwarderExpiredRequestError(raw []byte) (*GaslessForwarderERC2771ForwarderExpiredRequest, error) {
	out := new(GaslessForwarderERC2771ForwarderExpiredRequest)
	if err := gaslessForwarder.abi.UnpackIntoInterface(out, "ERC2771ForwarderExpiredRequest", raw); err != nil {
		return nil, err
	}
	return out, nil
}

// GaslessForwarderERC2771ForwarderInvalidSigner represents a ERC2771ForwarderInvalidSigner error raised by the GaslessForwarder contract.
type GaslessForwarderERC2771ForwarderInvalidSigner struct {
	Signer common.Address
	From   common.Address
}

// ErrorID returns the hash of canonical representation of the error's signature.
//
// Solidity: error ERC2771ForwarderInvalidSigner(address signer, address from)
func GaslessForwarderERC2771ForwarderInvalidSignerErrorID() common.Hash {
	return common.HexToHash("0xc845a056973bc1f7f2d7cd71736668c2145d9639779c36b557dd323c0d18f784")
}

// UnpackERC2771ForwarderInvalidSignerError is the Go binding used to decode the provided
// error data into the corresponding Go error struct.
//
// Solidity: error ERC2771ForwarderInvalidSigner(address signer, address from)
func (gaslessForwarder *GaslessForwarder) UnpackERC2771ForwarderInvalidSignerError(raw []byte) (*GaslessForwarderERC2771ForwarderInvalidSigner, error) {
	out := new(GaslessForwarderERC2771ForwarderInvalidSigner)
	if err := gaslessForwarder.abi.UnpackIntoInterface(out, "ERC2771ForwarderInvalidSigner", raw); err != nil {
		return nil, err
	}
	return out, nil
}

// GaslessForwarderERC2771ForwarderMismatchedValue represents a ERC2771ForwarderMismatchedValue error raised by the GaslessForwarder contract.
type GaslessForwarderERC2771ForwarderMismatchedValue struct {
	RequestedValue *big.Int
	MsgValue       *big.Int
}

// ErrorID returns the hash of canonical representation of the error's signature.
//
// Solidity: error ERC2771ForwarderMismatchedValue(uint256 requestedValue, uint256 msgValue)
func GaslessForwarderERC2771ForwarderMismatchedValueErrorID() common.Hash {
	return common.HexToHash("0x70647f79f9d7612ec5cfa541f407ca826be01b69a9a7b3e583781b1002fd93c7")
}

// UnpackERC2771ForwarderMismatchedValueError is the Go binding used to decode the provided
// error data into the corresponding Go error struct.
//
// Solidity: error ERC2771ForwarderMismatchedValue(uint256 requestedValue, uint256 msgValue)
func (gaslessForwarder *GaslessForwarder) UnpackERC2771ForwarderMismatchedValueError(raw []byte) (*GaslessForwarderERC2771ForwarderMismatchedValue, error) {
	out := new(GaslessForwarderERC2771ForwarderMismatchedValue)
	if err := gaslessForwarder.abi.UnpackIntoInterface(out, "ERC2771ForwarderMismatchedValue", raw); err != nil {
		return nil, err
	}
	return out, nil
}

// GaslessForwarderERC2771ForwarderNoRefundReceiver represents a ERC2771ForwarderNoRefundReceiver error raised by the GaslessForwarder contract.
type GaslessForwarderERC2771ForwarderNoRefundReceiver struct {
}

// ErrorID returns the hash of canonical representation of the error's signature.
//
// Solidity: error ERC2771ForwarderNoRefundReceiver()
func GaslessForwarderERC2771ForwarderNoRefundReceiverErrorID() common.Hash {
	return common.HexToHash("0x39c6e3b7b0f4f5b4730e09857d580d1f1e91f3879ee5f0570f6903a7f4de2be1")
}

// UnpackERC2771ForwarderNoRefundReceiverError is the Go binding used to decode the provided
// error data into the corresponding Go error struct.
//
// Solidity: error ERC2771ForwarderNoRefundReceiver()
func (gaslessForwarder *GaslessForwarder) UnpackERC2771ForwarderNoRefundReceiverError(raw []byte) (*GaslessForwarderERC2771ForwarderNoRefundReceiver, error) {
	out := new(GaslessForwarderERC2771ForwarderNoRefundReceiver)
	if err := gaslessForwarder.abi.UnpackIntoInterface(out, "ERC2771ForwarderNoRefundReceiver", raw); err != nil {
		return nil, err
	}
	return out, nil
}

// GaslessForwarderERC2771UntrustfulTarget represents a ERC2771UntrustfulTarget error raised by the GaslessForwarder contract.
type GaslessForwarderERC2771UntrustfulTarget struct {
	Target    common.Address
	Forwarder common.Address
}

// ErrorID returns the hash of canonical representation of the error's signature.
//
// Solidity: error ERC2771UntrustfulTarget(address target, address forwarder)
func GaslessForwarderERC2771UntrustfulTargetErrorID() common.Hash {
	return common.HexToHash("0xd2650cd17abcf9f73bc10fd31970fbe854729f4bab904be0d9865a7e3773aa63")
}

// UnpackERC2771UntrustfulTargetError is the Go binding used to decode the provided
// error data into the corresponding Go error struct.
//
// Solidity: error ERC2771UntrustfulTarget(address target, address forwarder)
func (gaslessForwarder *GaslessForwarder) UnpackERC2771UntrustfulTargetError(raw []byte) (*GaslessForwarderERC2771UntrustfulTarget, error) {
	out := new(GaslessForwarderERC2771UntrustfulTarget)
	if err := gaslessForwarder.abi.UnpackIntoInterface(out, "ERC2771UntrustfulTarget", raw); err != nil {
		return nil, err
	}
	return out, nil
}

// GaslessForwarderFailedCall represents a FailedCall error raised by the GaslessForwarder contract.
type GaslessForwarderFailedCall struct {
}

// ErrorID returns the hash of canonical representation of the error's signature.
//
// Solidity: error FailedCall()
func GaslessForwarderFailedCallErrorID() common.Hash {
	return common.HexToHash("0xd6bda27508c0fb6d8a39b4b122878dab26f731a7d4e4abe711dd3731899052a4")
}

// UnpackFailedCallError is the Go binding used to decode the provided
// error data into the corresponding Go error struct.
//
// Solidity: error FailedCall()
func (gaslessForwarder *GaslessForwarder) UnpackFailedCallError(raw []byte) (*GaslessForwarderFailedCall, error) {
	out := new(GaslessForwarderFailedCall)
	if err := gaslessForwarder.abi.UnpackIntoInterface(out, "FailedCall", raw); err != nil {
		return nil, err
	}
	return out, nil
}

// GaslessForwarderInsufficientBalance represents a InsufficientBalance error raised by the GaslessForwarder contract.
type GaslessForwarderInsufficientBalance struct {
	Balance *big.Int
	Needed  *big.Int
}

// ErrorID returns the hash of canonical representation of the error's signature.
//
// Solidity: error InsufficientBalance(uint256 balance, uint256 needed)
func GaslessForwarderInsufficientBalanceErrorID() common.Hash {
	return common.HexToHash("0xcf4791818fba6e019216eb4864093b4947f674afada5d305e57d598b641dad1d")
}

// UnpackInsufficientBalanceError is the Go binding used to decode the provided
// error data into the corresponding Go error struct.
//
// Solidity: error InsufficientBalance(uint256 balance, uint256 needed)
func (gaslessForwarder *GaslessForwarder) UnpackInsufficientBalanceError(raw []byte) (*GaslessForwarderInsufficientBalance, error) {
	out := new(GaslessForwarderInsufficientBalance)
	if err := gaslessForwarder.abi.UnpackIntoInterface(out, "InsufficientBalance", raw); err != nil {
		return nil, err
	}
	return out, nil
}

// GaslessForwarderInvalidAccountNonce represents a InvalidAccountNonce error raised by the GaslessForwarder contract.
type GaslessForwarderInvalidAccountNonce struct {
	Account      common.Address
	CurrentNonce *big.Int
}

// ErrorID returns the hash of canonical representation of the error's signature.
//
// Solidity: error InvalidAccountNonce(address account, uint256 currentNonce)
func GaslessForwarderInvalidAccountNonceErrorID() common.Hash {
	return common.HexToHash("0x752d88c0de02638abf10e8e31861e4c68dc1f3a1e7d840e580683f2c282bfc7a")
}

// UnpackInvalidAccountNonceError is the Go binding used to decode the provided
// error data into the corresponding Go error struct.
//
// Solidity: error InvalidAccountNonce(address account, uint256 currentNonce)
func (gaslessForwarder *GaslessForwarder) UnpackInvalidAccountNonceError(raw []byte) (*GaslessForwarderInvalidAccountNonce, error) {
	out := new(GaslessForwarderInvalidAccountNonce)
	if err := gaslessForwarder.abi.UnpackIntoInterface(out, "InvalidAccountNonce", raw); err != nil {
		return nil, err
	}
	return out, nil
}

// GaslessForwarderInvalidShortString represents a InvalidShortString error raised by the GaslessForwarder contract.
type GaslessForwarderInvalidShortString struct {
}

// ErrorID returns the hash of canonical representation of the error's signature.
//
// Solidity: error InvalidShortString()
func GaslessForwarderInvalidShortStringErrorID() common.Hash {
	return common.HexToHash("0xb3512b0c6163e5f0bafab72bb631b9d58cd7a731b082f910338aa21c83d5c274")
}

// UnpackInvalidShortStringError is the Go binding used to decode the provided
// error data into the corresponding Go error struct.
//
// Solidity: error InvalidShortString()
func (gaslessForwarder *GaslessForwarder) UnpackInvalidShortStringError(raw []byte) (*GaslessForwarderInvalidShortString, error) {
	out := new(GaslessForwarderInvalidShortString)
	if err := gaslessForwarder.abi.UnpackIntoInterface(out, "InvalidShortString", raw); err != nil {
		return nil, err
	}
	return out, nil
}

// GaslessForwarderStringTooLong represents a StringTooLong error raised by the GaslessForwarder contract.
type GaslessForwarderStringTooLong struct {
	Str string
}

// ErrorID returns the hash of canonical representation of the error's signature.
//
// Solidity: error StringTooLong(string str)
func GaslessForwarderStringTooLongErrorID() common.Hash {
	return common.HexToHash("0x305a27a93f8e33b7392df0a0f91d6fc63847395853c45991eec52dbf24d72381")
}

// UnpackStringTooLongError is the Go binding used to decode the provided
// error data into the corresponding Go error struct.
//
// Solidity: error StringTooLong(string str)
func (gaslessForwarder *GaslessForwarder) UnpackStringTooLongError(raw []byte) (*GaslessForwarderStringTooLong, error) {
	out := new(GaslessForwarderStringTooLong)
	if err := gaslessForwarder.abi.UnpackIntoInterface(out, "StringTooLong", raw); err != nil {
		return nil, err
	}
	return out, nil
}
