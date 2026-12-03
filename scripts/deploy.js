import assert from "node:assert/strict";
import { writeFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { ContractFactory, formatEther } from "ethers";
import { DEPLOYMENT_URL, SEPOLIA_CHAIN_ID, TOKEN_A, TOKEN_B, UNISWAP_V2_ROUTER, connectSepolia, txUrl, waitUntil } from "./sepolia.js";

const { provider, wallet, address } = await connectSepolia();

try {
  const balance = await provider.getBalance(address);
  assert.ok(balance > 0n, "Недостатньо Sepolia ETH для газу");

  const vaultArt = await artifacts.readArtifact("AutoCompoundVault");
  console.log("Deployer:", address, "| Balance:", formatEther(balance), "ETH");

  const contract = await new ContractFactory(vaultArt.abi, vaultArt.bytecode, wallet).deploy(
    TOKEN_A,
    TOKEN_B,
    UNISWAP_V2_ROUTER,
    "Vault MoiseienkoCoin",
    "vMSC"
  );
  const tx = contract.deploymentTransaction();
  console.log(`  [tx] AutoCompoundVault: ${tx.hash}`);
  const receipt = await tx.wait(1);
  assert.equal(receipt.status, 1, "Помилка розгортання AutoCompoundVault");

  const vaultAddr = await contract.getAddress();
  await waitUntil(async () => (await provider.getCode(vaultAddr)) !== "0x", "AutoCompoundVault");

  const deployment = {
    network: "sepolia",
    chainId: Number(SEPOLIA_CHAIN_ID),
    deployer: address,
    underlyingAsset: TOKEN_A,
    rewardToken: TOKEN_B,
    router: UNISWAP_V2_ROUTER,
    vault: vaultAddr,
    deployTx: receipt.hash,
  };
  writeFileSync(DEPLOYMENT_URL, `${JSON.stringify(deployment, null, 2)}\n`, "utf8");

  console.log(`Vault: ${await contract.name()} (${await contract.symbol()}) -> ${vaultAddr}`);
  console.log("underlyingAsset (MSC):", await contract.underlyingAsset());
  console.log("rewardToken (MFT):", await contract.rewardToken());
  console.log("Router:", await contract.router());
  console.log("Tx:", txUrl(receipt.hash));
} finally {
  provider.destroy();
}
