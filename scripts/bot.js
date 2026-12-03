import { existsSync, readFileSync } from "node:fs";
import { Contract, formatEther, parseEther } from "ethers";
import { DEPLOYMENT_URL, connectSepolia, sendTx, txUrl } from "./sepolia.js";

if (!existsSync(DEPLOYMENT_URL)) throw new Error("Спочатку виконайте: npm.cmd run deploy");
const { engine: engineAddr, borrower } = JSON.parse(readFileSync(DEPLOYMENT_URL, "utf8"));
const { provider, wallet } = await connectSepolia();

const engineAbi = [
  "function sUsdMinted(address user) view returns (uint256)",
  "function getHealthFactor(address user) view returns (uint256)",
  "function liquidate(address user) external",
];
const engine = new Contract(engineAddr, engineAbi, wallet);
const fmt = val => Number(formatEther(val)).toFixed(4);

console.log(`Запуск бота-ліквідатора. Моніторинг позиції ${borrower} (інтервал 12с)...`);

try {
  while (true) {
    try {
      const [debt, hf] = await Promise.all([engine.sUsdMinted(borrower), engine.getHealthFactor(borrower)]);
      const time = new Date().toTimeString().slice(0, 8);
      if (debt === 0n) {
        console.log(`[${time}] Борг 0 mUSD — очікування відкриття позиції...`);
      } else {
        console.log(`[${time}] Позиція ${borrower} | Борг: ${fmt(debt)} mUSD | HF: ${fmt(hf)}`);
        if (hf < parseEther("1")) {
          console.log("[УВАГА] Виявлено неплатоспроможну позицію (HF < 1.0)! Ініціалізація ліквідації...");
          const receipt = await sendTx(engine.liquidate(borrower, { gasLimit: 1_000_000n }), "liquidate");
          console.log(`[УСПІХ] Позицію ліквідовано у блоці ${receipt.blockNumber} | Gas: ${receipt.gasUsed}`);
          console.log(`Tx: ${receipt.hash}`);
          console.log(`Etherscan: ${txUrl(receipt.hash)}`);
          break;
        }
      }
    } catch (err) {
      console.error("Помилка моніторингу:", err.shortMessage || err.message);
    }
    await new Promise(r => setTimeout(r, 12000));
  }
} finally {
  provider.destroy();
}
