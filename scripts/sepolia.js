import assert from "node:assert/strict";
import { JsonRpcProvider, Wallet } from "ethers";

export const SEPOLIA_CHAIN_ID = 11155111n;
export const UNISWAP_V2_ROUTER = "0xeE567Fe1712Faf6149d80dA1E6934E354124CfE3";
export const UNISWAP_V2_FACTORY = "0xF62c03E08ada871A0bEb309762E260a7a6a880E6";
export const DEPLOYMENT_URL = new URL("../deployment.json", import.meta.url);
export const txUrl = hash => `https://sepolia.etherscan.io/tx/${hash}`;

export async function connectSepolia({ requireWallet = true } = {}) {
  const rpc = process.env.SEPOLIA_RPC_URL;
  if (!rpc || rpc.includes("YOUR_API_KEY")) throw new Error("Вкажіть SEPOLIA_RPC_URL у .env");

  const provider = new JsonRpcProvider(rpc, Number(SEPOLIA_CHAIN_ID), { cacheTimeout: -1 });
  try {
    assert.equal((await provider.getNetwork()).chainId, SEPOLIA_CHAIN_ID, "Потрібна мережа Sepolia");
    if (!requireWallet) return { provider };
    const key = process.env.PRIVATE_KEY || "";
    if (!/^0x[0-9a-fA-F]{64}$/.test(key)) throw new Error("Вкажіть коректний PRIVATE_KEY у .env");
    const wallet = new Wallet(key, provider);
    return { provider, wallet, address: wallet.address };
  } catch (err) {
    provider.destroy();
    throw err;
  }
}

export async function sendTx(txPromise, label) {
  const tx = await txPromise;
  console.log(`  [tx] ${label}: ${tx.hash}`);
  const receipt = await tx.wait(1);
  assert.equal(receipt.status, 1, `Відхилено: ${label}`);
  await new Promise(r => setTimeout(r, 1500));
  return receipt;
}

export async function waitUntil(fn, label, attempts = 15, delayMs = 2000) {
  for (let i = 1; i <= attempts; i++) {
    const val = await fn();
    if (val) return val;
    if (i < attempts) await new Promise(r => setTimeout(r, delayMs));
  }
  throw new Error(`Тайм-аут RPC: ${label}`);
}
