// SPDX-License-Identifier: MIT
pragma solidity ^0.8.28;

import {ReentrancyGuard} from "@openzeppelin/contracts/utils/ReentrancyGuard.sol";
import {StableCoin} from "./StableCoin.sol";

contract StableEngine is ReentrancyGuard {
    StableCoin public immutable sUsd;

    uint256 public constant COLLATERAL_RATIO = 150;
    uint256 public constant MIN_HEALTH_FACTOR = 1e18;

    uint256 public mockEthUsdPrice = 2000e18;

    mapping(address => uint256) public collateralDeposited;
    mapping(address => uint256) public sUsdMinted;

    event CollateralDeposited(address indexed user, uint256 amount);
    event StablecoinMinted(address indexed user, uint256 amount);
    event StablecoinBurned(address indexed user, uint256 amount);
    event CollateralWithdrawn(address indexed user, uint256 amount);

    constructor(address _sUsdAddress) {
        require(_sUsdAddress != address(0), "Invalid stablecoin address");
        sUsd = StableCoin(_sUsdAddress);
    }

    function depositCollateral() external payable {
        require(msg.value > 0, "Needs more than 0");
        collateralDeposited[msg.sender] += msg.value;
        emit CollateralDeposited(msg.sender, msg.value);
    }

    function mintStablecoin(uint256 _sUsdAmount) external {
        require(_sUsdAmount > 0, "Needs more than 0");
        sUsdMinted[msg.sender] += _sUsdAmount;
        _revertIfHealthFactorIsBroken(msg.sender);
        sUsd.mint(msg.sender, _sUsdAmount);
        emit StablecoinMinted(msg.sender, _sUsdAmount);
    }

    function burnStablecoin(uint256 _amount) external {
        require(_amount > 0, "Needs more than 0");
        require(_amount <= sUsdMinted[msg.sender], "Exceeds minted debt");
        sUsdMinted[msg.sender] -= _amount;
        sUsd.burn(msg.sender, _amount);
        emit StablecoinBurned(msg.sender, _amount);
    }

    function withdrawCollateral(uint256 _amount) external nonReentrant {
        require(_amount > 0, "Needs more than 0");
        require(_amount <= collateralDeposited[msg.sender], "Insufficient collateral");

        collateralDeposited[msg.sender] -= _amount;
        _revertIfHealthFactorIsBroken(msg.sender);

        (bool success, ) = payable(msg.sender).call{value: _amount}("");
        require(success, "ETH transfer failed");
        emit CollateralWithdrawn(msg.sender, _amount);
    }

    function setMockOraclePrice(uint256 _newPrice) external {
        require(_newPrice > 0, "Price must be positive");
        mockEthUsdPrice = _newPrice;
    }

    function getMaxMintable(address user) public view returns (uint256) {
        uint256 collateralValueInUsd = getUsdValue(collateralDeposited[user]);
        uint256 maxDebt = (collateralValueInUsd * 100) / COLLATERAL_RATIO;
        return maxDebt > sUsdMinted[user] ? maxDebt - sUsdMinted[user] : 0;
    }

    function getHealthFactor(address user) public view returns (uint256) {
        uint256 debt = sUsdMinted[user];
        if (debt == 0) return type(uint256).max;
        uint256 collateralValueInUsd = getUsdValue(collateralDeposited[user]);
        uint256 collateralAdjustedForThreshold = (collateralValueInUsd * 100) / COLLATERAL_RATIO;
        return (collateralAdjustedForThreshold * 1e18) / debt;
    }

    function getUsdValue(uint256 ethAmount) public view returns (uint256) {
        return (ethAmount * mockEthUsdPrice) / 1e18;
    }

    function _revertIfHealthFactorIsBroken(address user) internal view {
        uint256 userHealthFactor = getHealthFactor(user);
        require(userHealthFactor >= MIN_HEALTH_FACTOR, "Health factor is broken (under 1.0)");
    }
}
