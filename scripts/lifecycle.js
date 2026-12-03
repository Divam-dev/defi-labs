import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { Contract, formatEther, parseEther } from "ethers";
import { DEPLOYMENT_URL, connectSepolia, sendTx, txUrl, waitUntil } from "./sepolia.js";

if (!existsSync(DEPLOYMENT_URL)) throw new Error("Спочатку виконайте: npm.cmd run deploy");
const dep = JSON.parse(readFileSync(DEPLOYMENT_URL, "utf8"));
const { provider, wallet, address } = await connectSepolia();

const erc20Abi = [
  "function approve(address spender, uint256 amount) returns (bool)",
  "function allowance(address owner, address spender) view returns (uint256)",
  "function transfer(address to, uint256 amount) returns (bool)",
  "function balanceOf(address owner) view returns (uint256)",
];

try {
  const vaultArt = await artifacts.readArtifact("AutoCompoundVault");
  const vault = new Contract(dep.vault, vaultArt.abi, wallet);
  const tokenA = new Contract(dep.underlyingAsset, erc20Abi, wallet);
  const tokenB = new Contract(dep.rewardToken, erc20Abi, wallet);

  const depositAmt = parseEther("1000");
  const rewardAmt = parseEther("200");

  console.log("=== Step 1: Approve & Deposit 1000 MSC ===");
  await sendTx(tokenA.approve(dep.vault, depositAmt), "Approve 1000 MSC");
  await waitUntil(async () => (await tokenA.allowance(address, dep.vault)) >= depositAmt, "allowance MSC");

  const depTx = await sendTx(vault.deposit(depositAmt, { gasLimit: 1_000_000n }), "deposit(1000 MSC)");
  const shares = await waitUntil(async () => { const s = await vault.balanceOf(address); return s > 0n ? s : null; }, "shares");
  const assetsBefore = await vault.convertToAssets(shares);
  console.log(`Deposited: 1000.0 MSC | Shares received: ${formatEther(shares)} vMSC`);
  console.log(`convertToAssets (before compound): ${formatEther(assetsBefore)} MSC | Tx: ${txUrl(depTx.hash)}`);

  console.log("\n=== Step 2: Send 200 MFT Reward to Vault ===");
  const rewTx = await sendTx(tokenB.transfer(dep.vault, rewardAmt), "Transfer 200 MFT -> Vault");
  await waitUntil(async () => (await tokenB.balanceOf(dep.vault)) >= rewardAmt, "Vault reward balance");
  console.log(`Vault MFT reward balance: ${formatEther(await tokenB.balanceOf(dep.vault))} MFT | Tx: ${txUrl(rewTx.hash)}`);

  console.log("\n=== Step 3: Execute compound() ===");
  const compTx = await sendTx(vault.compound({ gasLimit: 1_000_000n }), "vault.compound()");
  await waitUntil(async () => (await tokenB.balanceOf(dep.vault)) === 0n && (await vault.totalAssets()) > depositAmt, "compound");
  const assetsAfter = await vault.convertToAssets(shares);
  assert.ok(assetsAfter > assetsBefore, "Вартість акцій має зрости після компаундингу");
  console.log(`Reinvested: +${formatEther(assetsAfter - assetsBefore)} MSC | totalAssets(): ${formatEther(await vault.totalAssets())} MSC`);
  console.log(`Tx: ${txUrl(compTx.hash)}`);

  console.log("\n=== Step 4: Share Appreciation & Withdraw ===");
  console.log(`Shares: ${formatEther(shares)} vMSC (без змін)`);
  console.log(`convertToAssets: ${formatEther(assetsBefore)} -> ${formatEther(assetsAfter)} MSC (+${formatEther(assetsAfter - assetsBefore)} MSC)`);

  const balBefore = await tokenA.balanceOf(address);
  const wdTx = await sendTx(vault.withdraw(shares, { gasLimit: 1_000_000n }), "withdraw(shares)");
  await waitUntil(async () => (await vault.balanceOf(address)) === 0n && (await tokenA.balanceOf(address)) > balBefore, "withdraw");
  const withdrawn = (await tokenA.balanceOf(address)) - balBefore;
  console.log(`Withdrawn to wallet: ${formatEther(withdrawn)} MSC (> 1000 MSC) | Tx: ${txUrl(wdTx.hash)}`);
  console.log("All Lab 7 Vault checks: PASS");
} finally {
  provider.destroy();
}
