// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";

contract MockProtocol is Ownable {
    uint256 public fee;

    event FeeUpdated(uint256 oldFee, uint256 newFee, address updatedBy);

    constructor(uint256 initialFee) Ownable(msg.sender) {
        fee = initialFee;
    }

    function setFee(uint256 newFee) external onlyOwner {
        uint256 oldFee = fee;
        fee = newFee;
        emit FeeUpdated(oldFee, newFee, msg.sender);
    }
}
