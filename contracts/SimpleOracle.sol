// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

contract SimpleOracle {
    address public owner;
    uint256 public btcPrice;

    event PriceRequested(address caller);
    event PriceUpdated(uint256 newPrice, uint256 timestamp);

    modifier onlyOwner() {
        require(msg.sender == owner, "Not owner");
        _;
    }

    constructor() {
        owner = msg.sender;
    }

    function requestPriceUpdate() external {
        emit PriceRequested(msg.sender);
    }

    function updatePrice(uint256 _price) external onlyOwner {
        btcPrice = _price;
        emit PriceUpdated(_price, block.timestamp);
    }
}
