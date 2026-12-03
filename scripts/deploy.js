import assert from "node:assert/strict";
import { writeFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { ContractFactory, formatEther } from "ethers";
import {
  ARBITRUM_SEPOLIA,
  DEPLOYMENT_URL,
  SEPOLIA,
  arbTxUrl,
  connectChain,
  sepoliaTxUrl,
  waitUntil,
} from "./networks.js";

const sep = await connectChain(process.env.SEPOLIA_RPC_URL, SEPOLIA.chainId);
const arb = await connectChain(
  process.env.ARBITRUM_SEPOLIA_RPC_URL || "https://sepolia-rollup.arbitrum.io/rpc",
  ARBITRUM_SEPOLIA.chainId
);

try {
  const sepBal = await sep.provider.getBalance(sep.address);
  const arbBal = await arb.provider.getBalance(arb.address);
  console.log("Deployer:", sep.address);
  console.log(`Sepolia ETH: ${formatEther(sepBal)} | Arbitrum Sepolia ETH: ${formatEther(arbBal)}`);
  assert.ok(sepBal > 0n && arbBal > 0n, "Потрібен ETH у Sepolia та Arbitrum Sepolia");

  console.log("\n=== Step 1: Deploy CrossChainMessenger on Ethereum Sepolia (L1) ===");
  const msgArt = await artifacts.readArtifact("CrossChainMessenger");
  const messenger = await new ContractFactory(msgArt.abi, msgArt.bytecode, sep.wallet).deploy(
    SEPOLIA.router,
    SEPOLIA.link
  );
  const msgTx = messenger.deploymentTransaction();
  console.log(`  [tx] CrossChainMessenger: ${msgTx.hash}`);
  const msgRec = await msgTx.wait(1);
  assert.equal(msgRec.status, 1, "Помилка розгортання CrossChainMessenger");
  const messengerAddr = await messenger.getAddress();
  await waitUntil(async () => (await sep.provider.getCode(messengerAddr)) !== "0x", "Messenger code");
  console.log(`CrossChainMessenger (Sepolia): ${messengerAddr}`);
  console.log(`Tx: ${sepoliaTxUrl(msgRec.hash)}`);

  console.log("\n=== Step 2: Deploy CrossChainReceiver on Arbitrum Sepolia (L2) ===");
  const recArt = await artifacts.readArtifact("CrossChainReceiver");
  const receiver = await new ContractFactory(recArt.abi, recArt.bytecode, arb.wallet).deploy(
    ARBITRUM_SEPOLIA.router
  );
  const recTx = receiver.deploymentTransaction();
  console.log(`  [tx] CrossChainReceiver: ${recTx.hash}`);
  const recRec = await recTx.wait(1);
  assert.equal(recRec.status, 1, "Помилка розгортання CrossChainReceiver");
  const receiverAddr = await receiver.getAddress();
  await waitUntil(async () => (await arb.provider.getCode(receiverAddr)) !== "0x", "Receiver code");
  console.log(`CrossChainReceiver (Arbitrum Sepolia): ${receiverAddr}`);
  console.log(`Tx: ${arbTxUrl(recRec.hash)}`);

  const deployment = {
    deployer: sep.address,
    sepolia: { ...SEPOLIA, chainId: Number(SEPOLIA.chainId), selector: SEPOLIA.selector.toString(), messenger: messengerAddr, deployTx: msgRec.hash },
    arbitrumSepolia: { ...ARBITRUM_SEPOLIA, chainId: Number(ARBITRUM_SEPOLIA.chainId), selector: ARBITRUM_SEPOLIA.selector.toString(), receiver: receiverAddr, deployTx: recRec.hash },
  };
  writeFileSync(DEPLOYMENT_URL, `${JSON.stringify(deployment, null, 2)}\n`, "utf8");
} finally {
  sep.provider.destroy();
  arb.provider.destroy();
}
