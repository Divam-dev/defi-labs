import assert from "node:assert/strict";
import { writeFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { ContractFactory, formatEther, parseEther } from "ethers";
import { CHAINLINK_ETH_USD, DEPLOYMENT_URL, SEPOLIA_CHAIN_ID, connectSepolia, sendTx, txUrl, waitUntil } from "./sepolia.js";

const { provider, wallet, address } = await connectSepolia();

async function deployContract(artifact, args, label) {
  const contract = await new ContractFactory(artifact.abi, artifact.bytecode, wallet).deploy(...args);
  const tx = contract.deploymentTransaction();
  console.log(`  [tx] ${label}: ${tx.hash}`);
  const receipt = await tx.wait(1);
  assert.equal(receipt.status, 1, `Помилка розгортання: ${label}`);
  const addr = await contract.getAddress();
  await waitUntil(async () => (await provider.getCode(addr)) !== "0x", label);
  return { contract, addr, hash: receipt.hash };
}

try {
  const balance = await provider.getBalance(address);
  assert.ok(balance > 0n, "Недостатньо Sepolia ETH для газу");

  const coinArt = await artifacts.readArtifact("StableCoin");
  const engineArt = await artifacts.readArtifact("StableEngine");

  console.log("Deployer:", address, "| Balance:", formatEther(balance), "ETH");
  const coin = await deployContract(coinArt, [address], "MoiseienkoUSD (mUSD)");
  const engine = await deployContract(engineArt, [coin.addr, CHAINLINK_ETH_USD], "StableEngine");

  const ownTx = await sendTx(coin.contract.transferOwnership(engine.addr), "transferOwnership -> StableEngine");
  await waitUntil(async () => (await coin.contract.owner()).toLowerCase() === engine.addr.toLowerCase(), "owner");

  const ethUsd = await engine.contract.getUsdValue(parseEther("1"));
  const deployment = {
    network: "sepolia", chainId: Number(SEPOLIA_CHAIN_ID), borrower: address,
    priceFeed: CHAINLINK_ETH_USD, stableCoin: coin.addr, engine: engine.addr,
    deployTxs: { stableCoin: coin.hash, engine: engine.hash, transferOwnership: ownTx.hash },
  };
  writeFileSync(DEPLOYMENT_URL, `${JSON.stringify(deployment, null, 2)}\n`, "utf8");

  console.log("StableCoin (mUSD):", coin.addr, "| owner():", await coin.contract.owner());
  console.log("StableEngine:", engine.addr, "|", txUrl(engine.hash));
  console.log("Chainlink ETH/USD price: $" + formatEther(ethUsd));
} finally {
  provider.destroy();
}
