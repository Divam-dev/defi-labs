import assert from "node:assert/strict";
import { writeFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { ContractFactory, formatEther } from "ethers";
import { DEPLOYMENT_URL, SEPOLIA_CHAIN_ID, UNISWAP_V2_FACTORY, UNISWAP_V2_ROUTER, connectSepolia, txUrl, waitUntil } from "./sepolia.js";

const { provider, wallet, address } = await connectSepolia();

async function deployContract(artifact, args, label) {
  const contract = await new ContractFactory(artifact.abi, artifact.bytecode, wallet).deploy(...args);
  const tx = contract.deploymentTransaction();
  console.log(`  [tx] ${label}: ${tx.hash}`);
  const receipt = await tx.wait(1);
  assert.equal(receipt.status, 1, `Помилка розгортання: ${label}`);
  const addr = await contract.getAddress();
  await waitUntil(async () => (await provider.getCode(addr)) !== "0x", label);
  return { contract, addr, hash: receipt.hash };
}

try {
  const balance = await provider.getBalance(address);
  assert.ok(balance > 0n, "Недостатньо Sepolia ETH для газу");

  const tokenArt = await artifacts.readArtifact("AssetToken");
  const integratorArt = await artifacts.readArtifact("DefiIntegrator");

  console.log("Deployer:", address, "| Balance:", formatEther(balance), "ETH");
  const tokenA = await deployContract(tokenArt, ["MoiseienkoCoin", "MSC", 100000], "MoiseienkoCoin (MSC)");
  const tokenB = await deployContract(tokenArt, ["MockFiat", "MFT", 100000], "MockFiat (MFT)");
  const integrator = await deployContract(integratorArt, [UNISWAP_V2_ROUTER], "DefiIntegrator");

  const deployment = {
    network: "sepolia", chainId: Number(SEPOLIA_CHAIN_ID), deployer: address,
    router: UNISWAP_V2_ROUTER, factory: UNISWAP_V2_FACTORY,
    tokenA: tokenA.addr, tokenB: tokenB.addr, integrator: integrator.addr, pair: null,
    deployTxs: { tokenA: tokenA.hash, tokenB: tokenB.hash, integrator: integrator.hash },
  };
  writeFileSync(DEPLOYMENT_URL, `${JSON.stringify(deployment, null, 2)}\n`, "utf8");

  console.log("MSC:", tokenA.addr, "|", txUrl(tokenA.hash));
  console.log("MFT:", tokenB.addr, "|", txUrl(tokenB.hash));
  console.log("DefiIntegrator:", integrator.addr, "| Router:", await integrator.contract.uniswapRouter());
  console.log("Tx:", txUrl(integrator.hash));
} finally {
  provider.destroy();
}
