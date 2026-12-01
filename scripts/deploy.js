import { artifacts, network } from "hardhat";
import { ContractFactory, JsonRpcProvider, formatEther, parseEther } from "ethers";
import { existsSync, readFileSync, rmSync, writeFileSync } from "node:fs";

const configUrl = new URL("../config.json", import.meta.url);
const connection = await network.create();
let provider;

try {
  if (connection.networkConfig.type !== "http") {
    throw new Error("Run with --network localhost (npm.cmd run deploy)");
  }

  const rpcUrl = await connection.networkConfig.url.getUrl();
  provider = new JsonRpcProvider(rpcUrl, undefined, { cacheTimeout: -1 });
  const chainInfo = await provider.getNetwork();

  const owner = await provider.getSigner(0);
  const otherTrader = await provider.getSigner(1);
  const ownerAddress = await owner.getAddress();
  const otherAddress = await otherTrader.getAddress();

  const tokenArtifact = await artifacts.readArtifact("AssetToken");
  const poolArtifact = await artifacts.readArtifact("DexPool");

  const tokenFactory = new ContractFactory(tokenArtifact.abi, tokenArtifact.bytecode, owner);
  const tokenA = await tokenFactory.deploy("MoiseienkoCoin", "MSC", 100000);
  await tokenA.waitForDeployment();

  const tokenB = await tokenFactory.deploy("MockFiat", "MFT", 100000);
  await tokenB.waitForDeployment();

  const poolFactory = new ContractFactory(poolArtifact.abi, poolArtifact.bytecode, owner);
  const pool = await poolFactory.deploy(tokenA.target, tokenB.target);
  await pool.waitForDeployment();

  await (await tokenA.approve(pool.target, parseEther("1000"))).wait();
  await (await tokenB.approve(pool.target, parseEther("2000"))).wait();
  await (await pool.addLiquidity(parseEther("1000"), parseEther("2000"))).wait();

  await (await tokenA.transfer(otherAddress, parseEther("1000"))).wait();

  let existingConfig = {};
  if (existsSync(configUrl)) {
    existingConfig = JSON.parse(readFileSync(configUrl, "utf8"));
  }

  const nextConfig = {
    rpcUrl,
    chainId: Number(chainInfo.chainId),
    tokenAAddress: tokenA.target,
    tokenBAddress: tokenB.target,
    poolAddress: pool.target,
    startBlock: 0,
    database: existingConfig.database || "swaps.sqlite",
    port: existingConfig.port || 5000,
  };

  writeFileSync(configUrl, `${JSON.stringify(nextConfig, null, 2)}\n`, "utf8");

  for (const suffix of ["", "-wal", "-shm"]) {
    const dbUrl = new URL(`../${nextConfig.database}${suffix}`, import.meta.url);
    if (existsSync(dbUrl)) {
      try {
        rmSync(dbUrl, { force: true });
      } catch (err) {
        console.warn(
          `Warning: could not remove old ${nextConfig.database}${suffix} (${err.code || err.message}). ` +
            "Stop npm.cmd run backend before redeploying."
        );
      }
    }
  }

  const reserveA = await pool.reserveA();
  const reserveB = await pool.reserveB();
  const fee50 = await pool.getFeeBps(parseEther("50"));
  const fee51 = await pool.getFeeBps(parseEther("51"));

  console.log("=== Hardhat Deployment Summary ===");
  console.log("Network / Chain ID:", `${connection.networkName} (${nextConfig.chainId})`);
  console.log("Account #0 (Main Trader):", ownerAddress);
  console.log("Account #1 (Second Trader):", otherAddress);
  console.log("MoiseienkoCoin (MSC):", tokenA.target, "| Total Supply:", formatEther(await tokenA.totalSupply()), "MSC");
  console.log("MockFiat (MFT):", tokenB.target, "| Total Supply:", formatEther(await tokenB.totalSupply()), "MFT");
  console.log("DexPool:", pool.target);
  console.log("Initial reserves:", `${formatEther(reserveA)} MSC / ${formatEther(reserveB)} MFT`);
  console.log("Dynamic fee check:", `50 MSC -> ${Number(fee50) / 100}% | 51 MSC -> ${Number(fee51) / 100}%`);
  console.log("Account #1 MSC balance:", formatEther(await tokenA.balanceOf(otherAddress)), "MSC");
  console.log("config.json updated");
} finally {
  provider?.destroy();
  await connection.close();
}
