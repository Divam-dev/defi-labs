import { existsSync, readFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { Contract, JsonRpcProvider } from "ethers";
import { ARBITRUM_SEPOLIA, DEPLOYMENT_URL, ccipMsgUrl } from "./networks.js";

if (!existsSync(DEPLOYMENT_URL)) throw new Error("Спочатку виконайте: npm.cmd run deploy");
const dep = JSON.parse(readFileSync(DEPLOYMENT_URL, "utf8"));
const rpcUrl = process.env.ARBITRUM_SEPOLIA_RPC_URL || "https://sepolia-rollup.arbitrum.io/rpc";
const provider = new JsonRpcProvider(rpcUrl, Number(ARBITRUM_SEPOLIA.chainId), { cacheTimeout: -1 });

try {
  const art = await artifacts.readArtifact("CrossChainReceiver");
  const receiver = new Contract(dep.arbitrumSepolia.receiver, art.abi, provider);
  const [count, lastId, lastSel, lastSender, lastText] = await Promise.all([
    receiver.messagesCount(),
    receiver.lastMessageId(),
    receiver.lastSourceChainSelector(),
    receiver.lastSender(),
    receiver.lastReceivedText(),
  ]);

  console.log("=== Arbitrum Sepolia CrossChainReceiver State ===");
  console.log(`Receiver:       ${dep.arbitrumSepolia.receiver}`);
  console.log(`Messages count: ${count}`);
  console.log(`Last MessageId: ${lastId}`);
  console.log(`Source chain:   ${lastSel}`);
  console.log(`Last Sender:    ${lastSender}`);
  console.log(`Received text:  "${lastText}"`);
  console.log(`Arbiscan:       https://sepolia.arbiscan.io/address/${dep.arbitrumSepolia.receiver}`);

  const matched = dep.lastMessage?.messageId ? lastId === dep.lastMessage.messageId : count > 0n;
  if (count > 0n && matched) {
    console.log("Status: DELIVERED ON ARBITRUM SEPOLIA (PASS)");
  } else {
    console.log("Status: IN PROGRESS (доставка Sepolia -> Arbitrum Sepolia триває ~10-20 хв)");
    if (dep.lastMessage?.messageId) console.log(`CCIP Explorer: ${ccipMsgUrl(dep.lastMessage.messageId)}`);
  }
} finally {
  provider.destroy();
}
