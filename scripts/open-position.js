import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { Contract, formatEther, parseEther } from "ethers";
import { DEPLOYMENT_URL, connectSepolia, sendTx, txUrl, waitUntil } from "./sepolia.js";

if (!existsSync(DEPLOYMENT_URL)) throw new Error("Спочатку виконайте: npm.cmd run deploy");
const deployment = JSON.parse(readFileSync(DEPLOYMENT_URL, "utf8"));
const { provider, wallet, address } = await connectSepolia();

try {
  const engineArt = await artifacts.readArtifact("StableEngine");
  const engine = new Contract(deployment.engine, engineArt.abi, wallet);

  const collateralEth = parseEther("0.01");
  let collateral = await engine.collateralDeposited(address);
  let depTx = null;
  if (collateral < collateralEth) {
    depTx = await sendTx(engine.depositCollateral({ value: collateralEth }), "depositCollateral(0.01 ETH)");
    collateral = await waitUntil(async () => {
      const c = await engine.collateralDeposited(address);
      return c >= collateralEth ? c : null;
    }, "collateralDeposited");
  }

  const collateralUsd = await engine.getUsdValue(collateral);
  const targetMint = (((collateralUsd * 100n) / 150n) * 100n) / 110n; // цільовий HF ≈ 1.10

  const mintTx = await sendTx(engine.mintStablecoin(targetMint, { gasLimit: 1_000_000n }), "mintStablecoin");
  await waitUntil(async () => (await engine.sUsdMinted(address)) > 0n, "sUsdMinted");

  const [minted, hf] = await Promise.all([engine.sUsdMinted(address), engine.getHealthFactor(address)]);
  console.log(`Collateral: ${formatEther(collateral)} ETH ($${formatEther(collateralUsd)})`);
  console.log(`Minted: ${formatEther(minted)} mUSD | Health Factor: ${Number(formatEther(hf)).toFixed(4)}`);
  console.log(depTx ? `Deposit Tx: ${txUrl(depTx.hash)}` : `Existing collateral: ${formatEther(collateral)} ETH`);
  console.log("Mint Tx:", txUrl(mintTx.hash));
} finally {
  provider.destroy();
}
