import assert from "node:assert/strict";
import { writeFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { Contract, ContractFactory, formatEther } from "ethers";
import { DEPLOYMENT_URL, GOV_TOKEN, SEPOLIA_CHAIN_ID, connectSepolia, sendTx, txUrl, waitUntil } from "./sepolia.js";

const { provider, wallet, address } = await connectSepolia();

try {
  const ethBal = await provider.getBalance(address);
  const msc = new Contract(GOV_TOKEN, ["function balanceOf(address) view returns (uint256)"], provider);
  const mscBal = await msc.balanceOf(address);
  console.log(`Deployer: ${address} | ETH: ${formatEther(ethBal)} | MSC: ${formatEther(mscBal)}`);
  assert.ok(ethBal > 0n && mscBal > 0n, "Потрібен ETH і токени MSC у Sepolia");

  console.log("\n=== Step 1: Deploy SimpleDAO (Governance: MSC) ===");
  const daoArt = await artifacts.readArtifact("SimpleDAO");
  const dao = await new ContractFactory(daoArt.abi, daoArt.bytecode, wallet).deploy(GOV_TOKEN);
  const daoTx = dao.deploymentTransaction();
  console.log(`  [tx] SimpleDAO: ${daoTx.hash}`);
  const daoRec = await daoTx.wait(1);
  assert.equal(daoRec.status, 1, "Помилка розгортання SimpleDAO");
  const daoAddr = await dao.getAddress();
  await waitUntil(async () => (await provider.getCode(daoAddr)) !== "0x", "SimpleDAO code");
  console.log(`SimpleDAO: ${daoAddr} | Tx: ${txUrl(daoRec.hash)}`);

  console.log("\n=== Step 2: Deploy MockProtocol (initial fee = 1) ===");
  const protoArt = await artifacts.readArtifact("MockProtocol");
  const proto = await new ContractFactory(protoArt.abi, protoArt.bytecode, wallet).deploy(1);
  const protoTx = proto.deploymentTransaction();
  console.log(`  [tx] MockProtocol: ${protoTx.hash}`);
  const protoRec = await protoTx.wait(1);
  assert.equal(protoRec.status, 1, "Помилка розгортання MockProtocol");
  const protoAddr = await proto.getAddress();
  await waitUntil(async () => (await provider.getCode(protoAddr)) !== "0x", "MockProtocol code");
  console.log(`MockProtocol: ${protoAddr} | fee = ${await proto.fee()} | Tx: ${txUrl(protoRec.hash)}`);

  console.log("\n=== Step 3: Transfer MockProtocol Ownership to SimpleDAO ===");
  const ownRec = await sendTx(proto.transferOwnership(daoAddr, { gasLimit: 1_000_000n }), "transferOwnership(SimpleDAO)");
  await waitUntil(async () => (await proto.owner()).toLowerCase() === daoAddr.toLowerCase(), "MockProtocol.owner()");
  console.log(`MockProtocol.owner() -> ${await proto.owner()}`);
  console.log(`Tx: ${txUrl(ownRec.hash)}`);

  const deployment = {
    network: "sepolia",
    chainId: Number(SEPOLIA_CHAIN_ID),
    deployer: address,
    governanceToken: GOV_TOKEN,
    dao: daoAddr,
    mockProtocol: protoAddr,
    deployTxs: {
      dao: daoRec.hash,
      mockProtocol: protoRec.hash,
      transferOwnership: ownRec.hash,
    },
  };
  writeFileSync(DEPLOYMENT_URL, `${JSON.stringify(deployment, null, 2)}\n`, "utf8");
} finally {
  provider.destroy();
}
