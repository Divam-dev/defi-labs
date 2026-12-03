import assert from "node:assert/strict";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { Contract, formatEther } from "ethers";
import { DEPLOYMENT_URL, addrUrl, connectSepolia, sendTx, txUrl, waitUntil } from "./sepolia.js";

if (!existsSync(DEPLOYMENT_URL)) throw new Error("Спочатку виконайте: npm.cmd run deploy");
const dep = JSON.parse(readFileSync(DEPLOYMENT_URL, "utf8"));
const { provider, wallet, address } = await connectSepolia();

try {
  const [daoArt, protoArt] = await Promise.all([
    artifacts.readArtifact("SimpleDAO"),
    artifacts.readArtifact("MockProtocol"),
  ]);
  const dao = new Contract(dep.dao, daoArt.abi, wallet);
  const proto = new Contract(dep.mockProtocol, protoArt.abi, provider);

  console.log("=== Step 1: Encode setFee(10) & Create Proposal ===");
  const payload = proto.interface.encodeFunctionData("setFee", [10]);
  console.log(`Encoded setFee(10) payload: ${payload}`);
  const propRec = await sendTx(
    dao.createProposal(dep.mockProtocol, payload, "Proposal #0: Set MockProtocol fee to 10%", { gasLimit: 1_000_000n }),
    "createProposal"
  );
  const created = propRec.logs
    .map((log) => { try { return dao.interface.parseLog(log); } catch { return null; } })
    .find((p) => p?.name === "ProposalCreated");
  assert.ok(created, "Подію ProposalCreated не знайдено");
  const proposalId = created.args.id;
  const proposal = await waitUntil(async () => {
    const p = await dao.proposals(proposalId);
    return p.deadline > 0n ? p : null;
  }, "proposal deadline");
  console.log(`Proposal ID: ${proposalId} | Deadline: ${proposal.deadline} | Tx: ${txUrl(propRec.hash)}`);

  console.log("\n=== Step 2: Vote with MSC Governance Tokens ===");
  const voteRec = await sendTx(dao.vote(proposalId, true, { gasLimit: 1_000_000n }), "vote(FOR)");
  await waitUntil(() => dao.hasVoted(proposalId, address), "hasVoted");
  const voted = await dao.proposals(proposalId);
  console.log(`Yes votes: ${formatEther(voted.yesVotes)} MSC | Tx: ${txUrl(voteRec.hash)}`);

  console.log("\n=== Step 3: Wait for Voting Deadline & Execute Proposal ===");
  const feeBefore = await proto.fee();
  while (true) {
    const block = await provider.getBlock("latest");
    const rem = Number(proposal.deadline) - block.timestamp;
    if (rem <= 0) break;
    console.log(`  Waiting for deadline... ~${rem}s remaining (block ${block.number})`);
    await new Promise((r) => setTimeout(r, 6000));
  }

  const execRec = await sendTx(dao.executeProposal(proposalId, { gasLimit: 1_000_000n }), "executeProposal");
  await waitUntil(async () => (await proto.fee()) === 10n && (await dao.proposals(proposalId)).executed, "fee == 10");
  const feeAfter = await proto.fee();
  assert.equal(feeAfter, 10n, "Комісія має дорівнювати 10");

  dep.lastProposal = { id: Number(proposalId), payload, feeBefore: Number(feeBefore), feeAfter: Number(feeAfter), executeTx: execRec.hash };
  writeFileSync(DEPLOYMENT_URL, `${JSON.stringify(dep, null, 2)}\n`, "utf8");

  console.log(`MockProtocol.owner(): ${await proto.owner()}`);
  console.log(`MockProtocol.fee():   ${feeBefore} -> ${feeAfter}`);
  console.log(`Execute Tx:           ${txUrl(execRec.hash)}`);
  console.log(`MockProtocol Etherscan: ${addrUrl(dep.mockProtocol)}`);
  console.log("All Lab 9 DAO checks: PASS");
} finally {
  provider.destroy();
}
