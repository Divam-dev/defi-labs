import assert from "node:assert/strict";
import { JsonRpcProvider, Wallet } from "ethers";

export const DEPLOYMENT_URL = new URL("../deployment.json", import.meta.url);
export const SEPOLIA_CHAIN_ID = 11155111n;
export const GOV_TOKEN = "0xffb9Ea58148eF70bFf3bCD12c6fC0EeCf9C15d48"; // MoiseienkoCoin (MSC) з ЛР4

export async function connectSepolia() {
  const rpcUrl = process.env.SEPOLIA_RPC_URL?.trim();
  const privateKey = process.env.PRIVATE_KEY?.trim();
  if (!rpcUrl || !privateKey) throw new Error("Заповніть SEPOLIA_RPC_URL та PRIVATE_KEY у .env");

  const provider = new JsonRpcProvider(rpcUrl, Number(SEPOLIA_CHAIN_ID), { cacheTimeout: -1 });
  const net = await provider.getNetwork();
  if (net.chainId !== SEPOLIA_CHAIN_ID) {
    throw new Error(`Очікувався chainId Sepolia (11155111), отримано ${net.chainId}`);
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

export const txUrl = (hash) => `https://sepolia.etherscan.io/tx/${hash}`;
export const addrUrl = (addr) => `https://sepolia.etherscan.io/address/${addr}`;
