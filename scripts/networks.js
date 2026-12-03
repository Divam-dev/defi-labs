import assert from "node:assert/strict";
import { JsonRpcProvider, Wallet } from "ethers";

export const DEPLOYMENT_URL = new URL("../deployment.json", import.meta.url);

export const SEPOLIA = {
  chainId: 11155111n,
  selector: 16015286601757825753n,
  router: "0x0BF3dE8c5D3e8A2B34D2BEeB17ABfCeBaf363A59",
  link: "0x779877A7B0D9E8603169DdbD7836e478b4624789",
};

export const ARBITRUM_SEPOLIA = {
  chainId: 421614n,
  selector: 3478487238524512106n,
  router: "0x2a9C5afB0d0e4BAb2BCdaE109EC4b0c4Be15a165",
};

export async function connectChain(rpcUrl, expectedChainId) {
  const privateKey = process.env.PRIVATE_KEY?.trim();
  if (!rpcUrl || !privateKey) throw new Error("Заповніть RPC URL та PRIVATE_KEY у .env");

  const provider = new JsonRpcProvider(rpcUrl, Number(expectedChainId), { cacheTimeout: -1 });
  const net = await provider.getNetwork();
  if (net.chainId !== expectedChainId) {
    throw new Error(`Очікувався chainId ${expectedChainId}, отримано ${net.chainId}`);
  }
  const wallet = new Wallet(privateKey, provider);
  return { provider, wallet, address: await wallet.getAddress() };
}

export async function sendTx(txPromise, label) {
  const tx = await txPromise;
  console.log(`  [tx] ${label}: ${tx.hash}`);
  const receipt = await tx.wait(1);
  assert.equal(receipt.status, 1, `Транзакція не вдалася: ${label}`);
  await new Promise((r) => setTimeout(r, 1500));
  return receipt;
}

export async function waitUntil(fn, label, tries = 15, delayMs = 2000) {
  for (let i = 0; i < tries; i++) {
    const value = await fn();
    if (value) return value;
    await new Promise((r) => setTimeout(r, delayMs));
  }
  throw new Error(`Таймаут очікування стану в мережі: ${label}`);
}

export const sepoliaTxUrl = (h) => `https://sepolia.etherscan.io/tx/${h}`;
export const arbTxUrl = (h) => `https://sepolia.arbiscan.io/tx/${h}`;
export const ccipMsgUrl = (id) => `https://ccip.chain.link/msg/${id}`;
export const ccipTxUrl = (h) => `https://ccip.chain.link/tx/${h}`;
