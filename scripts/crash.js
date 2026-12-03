import { existsSync, readFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { Contract, formatEther, parseEther } from "ethers";
import { DEPLOYMENT_URL, connectSepolia, sendTx, txUrl, waitUntil } from "./sepolia.js";

if (!existsSync(DEPLOYMENT_URL)) throw new Error("Спочатку виконайте: npm.cmd run deploy");
const deployment = JSON.parse(readFileSync(DEPLOYMENT_URL, "utf8"));
const { provider, wallet } = await connectSepolia();

try {
  const engineArt = await artifacts.readArtifact("StableEngine");
  const engine = new Contract(deployment.engine, engineArt.abi, wallet);
  const borrower = deployment.borrower;

  const [colBefore, hfBefore] = await Promise.all([engine.collateralDeposited(borrower), engine.getHealthFactor(borrower)]);
  const loss = (colBefore * 20n) / 100n; // зменшуємо заставу на 20%, щоб HF впав з ~1.10 до ~0.88

  const receipt = await sendTx(engine.reduceCollateralForTesting(borrower, loss), "reduceCollateralForTesting(-20%)");
  await waitUntil(async () => (await engine.getHealthFactor(borrower)) < parseEther("1"), "HF < 1.0");

  const [colAfter, hfAfter] = await Promise.all([engine.collateralDeposited(borrower), engine.getHealthFactor(borrower)]);
  console.log(`Collateral: ${formatEther(colBefore)} -> ${formatEther(colAfter)} ETH`);
  console.log(`Health Factor: ${Number(formatEther(hfBefore)).toFixed(4)} -> ${Number(formatEther(hfAfter)).toFixed(4)} (< 1.0)`);
  console.log("Tx:", txUrl(receipt.hash));
} finally {
  provider.destroy();
}
