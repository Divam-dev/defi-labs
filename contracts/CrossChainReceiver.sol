// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

import {Client} from "@chainlink/contracts-ccip/src/v0.8/ccip/libraries/Client.sol";
import {CCIPReceiver} from "@chainlink/contracts-ccip/src/v0.8/ccip/applications/CCIPReceiver.sol";

contract CrossChainReceiver is CCIPReceiver {
    bytes32 public lastMessageId;
    uint64 public lastSourceChainSelector;
    address public lastSender;
    string public lastReceivedText;
    uint256 public messagesCount;

    event MessageReceived(
        bytes32 indexed messageId,
        uint64 indexed sourceChainSelector,
        address sender,
        string text
    );

    constructor(address _router) CCIPReceiver(_router) {}

    function _ccipReceive(Client.Any2EVMMessage memory any2EvmMessage) internal override {
        lastMessageId = any2EvmMessage.messageId;
        lastSourceChainSelector = any2EvmMessage.sourceChainSelector;
        lastSender = abi.decode(any2EvmMessage.sender, (address));
        lastReceivedText = abi.decode(any2EvmMessage.data, (string));
        messagesCount += 1;

        emit MessageReceived(lastMessageId, lastSourceChainSelector, lastSender, lastReceivedText);
    }
}
