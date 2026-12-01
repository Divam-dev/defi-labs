import assert from "node:assert/strict";
import { Contract, formatEther } from "ethers";
import { SEPOLIA_CHAIN_ID, UNISWAP_V2_FACTORY, UNISWAP_V2_ROUTER, connectSepolia } from "./sepolia.js";

const hasKey = /^0x[0-9a-fA-F]{64}$/.test(process.env.PRIVATE_KEY || "");
const { provider, address } = await connectSepolia({ requireWallet: hasKey });

try {
  assert.notEqual(await provider.getCode(UNISWAP_V2_ROUTER), "0x", "Router не знайдено");
  const router = new Contract(UNISWAP_V2_ROUTER, ["function factory() view returns (address)"], provider);
  const factory = await router.factory();
  assert.equal(factory.toLowerCase(), UNISWAP_V2_FACTORY.toLowerCase(), "Невірний Factory");

  console.log("Network: Ethereum Sepolia | Chain ID:", SEPOLIA_CHAIN_ID.toString());
  console.log("Latest block:", await provider.getBlockNumber());
  if (address) console.log("Wallet:", address, "| Balance:", formatEther(await provider.getBalance(address)), "ETH");
  console.log("Router:", UNISWAP_V2_ROUTER, "| Factory:", factory);
  console.log("Status: PASS");
} finally {
  provider.destroy();
}
