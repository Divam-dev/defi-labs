import assert from "node:assert/strict";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { Contract, formatEther } from "ethers";
import {
  ARBITRUM_SEPOLIA,
  DEPLOYMENT_URL,
  SEPOLIA,
  ccipMsgUrl,
  ccipTxUrl,
  connectChain,
  sendTx,
  sepoliaTxUrl,
  waitUntil,
} from "./networks.js";

if (!existsSync(DEPLOYMENT_URL)) throw new Error("Спочатку виконайте: npm.cmd run deploy");
const dep = JSON.parse(readFileSync(DEPLOYMENT_URL, "utf8"));
const { provider, wallet, address } = await connectChain(process.env.SEPOLIA_RPC_URL, SEPOLIA.chainId);

const linkAbi = [
  "function balanceOf(address owner) view returns (uint256)",
  "function transfer(address to, uint256 value) returns (bool)",
];

try {
  const msgArt = await artifacts.readArtifact("CrossChainMessenger");
  const messenger = new Contract(dep.sepolia.messenger, msgArt.abi, wallet);
  const link = new Contract(SEPOLIA.link, linkAbi, wallet);
  const messageText = process.env.CCIP_MESSAGE || "Hello Arbitrum Sepolia from Moiseienko (Lab 8)!";

  console.log("=== Step 1: Estimate CCIP Fee & Fund Messenger with LINK ===");
  const fee = await messenger.estimateFee(ARBITRUM_SEPOLIA.selector, dep.arbitrumSepolia.receiver, messageText);
  let messengerLink = await link.balanceOf(dep.sepolia.messenger);
  console.log(`Estimated CCIP fee: ${formatEther(fee)} LINK | Messenger balance: ${formatEther(messengerLink)} LINK`);

  if (messengerLink < fee) {
    const fundAmt = (fee * 150n) / 100n;
    const walletLink = await link.balanceOf(address);
    assert.ok(walletLink >= fundAmt, "Недостатньо LINK у гаманці Sepolia для оплати CCIP");
    await sendTx(link.transfer(dep.sepolia.messenger, fundAmt), `Fund Messenger (${formatEther(fundAmt)} LINK)`);
    messengerLink = await waitUntil(async () => {
      const b = await link.balanceOf(dep.sepolia.messenger);
      return b >= fee ? b : null;
    }, "Messenger LINK funding");
    console.log(`Messenger LINK balance after funding: ${formatEther(messengerLink)} LINK`);
  }

  console.log("\n=== Step 2: Send Cross-Chain Message (Sepolia -> Arbitrum Sepolia) ===");
  const receipt = await sendTx(
    messenger.sendMessage(ARBITRUM_SEPOLIA.selector, dep.arbitrumSepolia.receiver, messageText, { gasLimit: 1_000_000n }),
    "sendMessage"
  );
  const sentEvent = receipt.logs
    .map((log) => { try { return messenger.interface.parseLog(log); } catch { return null; } })
    .find((parsed) => parsed?.name === "MessageSent");
  assert.ok(sentEvent, "Подію MessageSent не знайдено у логах");

  const { messageId, feePaid } = sentEvent.args;
  dep.lastMessage = {
    txHash: receipt.hash,
    messageId,
    text: messageText,
    feePaidLink: formatEther(feePaid),
    blockNumber: receipt.blockNumber,
  };
  writeFileSync(DEPLOYMENT_URL, `${JSON.stringify(dep, null, 2)}\n`, "utf8");

  console.log(`[УСПІХ] Транзакцію включено у блок Sepolia (L1): ${receipt.blockNumber}`);
  console.log(`TxHash:    ${receipt.hash}`);
  console.log(`MessageId: ${messageId}`);
  console.log(`Fee paid:  ${formatEther(feePaid)} LINK`);
  console.log(`Sepolia Etherscan: ${sepoliaTxUrl(receipt.hash)}`);
  console.log(`CCIP Explorer (Msg): ${ccipMsgUrl(messageId)}`);
  console.log(`CCIP Explorer (Tx):  ${ccipTxUrl(receipt.hash)}`);
} finally {
  provider.destroy();
}
