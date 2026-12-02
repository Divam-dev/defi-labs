import assert from "node:assert/strict";
import { artifacts, network } from "hardhat";
import { BrowserProvider, ContractFactory, formatEther, parseEther } from "ethers";

const connection = await network.connect();
const provider = new BrowserProvider(connection.provider, undefined, { cacheTimeout: -1 });

try {
  const deployer = await provider.getSigner(0);
  const user = await provider.getSigner(1);
  const coinArt = await artifacts.readArtifact("StableCoin");
  const engineArt = await artifacts.readArtifact("StableEngine");

  const deploy = async (art, args) => {
    const c = await new ContractFactory(art.abi, art.bytecode, deployer).deploy(...args);
    await c.waitForDeployment();
    return c;
  };
  const fmtHf = hf => Number(formatEther(hf)).toFixed(4);

  console.log("=== Step 1: Deploy & Transfer Ownership ===");
  const stableCoin = await deploy(coinArt, [deployer.address]);
  const coinAddr = await stableCoin.getAddress();
  const engine = await deploy(engineArt, [coinAddr]);
  const engineAddr = await engine.getAddress();
  await (await stableCoin.transferOwnership(engineAddr)).wait();
  assert.equal(await stableCoin.owner(), engineAddr);

  console.log(`StableCoin: ${await stableCoin.name()} (${await stableCoin.symbol()}) -> ${coinAddr}`);
  console.log(`StableEngine: ${engineAddr} | owner(): ${await stableCoin.owner()}`);
  console.log(`Initial ETH/USD price: $${formatEther(await engine.mockEthUsdPrice())}`);

  console.log("\n=== Step 2: Deposit 2 ETH & Mint Max mUSD ===");
  const userEngine = engine.connect(user);
  await (await userEngine.depositCollateral({ value: parseEther("2") })).wait();
  const maxMint = await engine.getMaxMintable(user.address);

  let overLimitReverted = false;
  try { await (await userEngine.mintStablecoin(maxMint + 1n)).wait(); } catch { overLimitReverted = true; }
  assert.ok(overLimitReverted, "Mint above max limit must revert");

  await (await userEngine.mintStablecoin(maxMint)).wait();
  const collateral = await engine.collateralDeposited(user.address);
  console.log(`Collateral: ${formatEther(collateral)} ETH ($${formatEther(await engine.getUsdValue(collateral))})`);
  console.log(`Minted max: ${formatEther(await engine.sUsdMinted(user.address))} mUSD`);
  console.log(`User mUSD balance: ${formatEther(await stableCoin.balanceOf(user.address))} mUSD`);
  console.log(`Health Factor: ${fmtHf(await engine.getHealthFactor(user.address))}`);

  console.log("\n=== Step 3: Attempt withdrawCollateral(1 ETH) ===");
  let reverted = false;
  try {
    await (await userEngine.withdrawCollateral(parseEther("1"))).wait();
  } catch (err) {
    reverted = true;
    console.log("Revert reason:", err.reason || err.shortMessage || err.message);
    console.log("Захист спрацював успішно: транзакцію зняття 1 ETH відхилено (Revert)");
  }
  assert.ok(reverted, "withdrawCollateral(1 ETH) must revert when HF breaks");

  console.log("\n=== Step 4: Burn 1400 mUSD & Withdraw 1 ETH ===");
  await (await userEngine.burnStablecoin(parseEther("1400"))).wait();
  console.log(`Debt after burn: ${formatEther(await engine.sUsdMinted(user.address))} mUSD | HF: ${fmtHf(await engine.getHealthFactor(user.address))}`);
  await (await userEngine.withdrawCollateral(parseEther("1"))).wait();
  console.log(`Collateral after withdraw: ${formatEther(await engine.collateralDeposited(user.address))} ETH | HF: ${fmtHf(await engine.getHealthFactor(user.address))}`);

  console.log("\n=== Step 5: Oracle Price Drop ($2000 -> $1500) ===");
  await (await engine.setMockOraclePrice(parseEther("1500"))).wait();
  const remCollateral = await engine.collateralDeposited(user.address);
  const newHf = await engine.getHealthFactor(user.address);
  console.log(`Collateral USD value: $${formatEther(await engine.getUsdValue(remCollateral))}`);
  console.log(`Health Factor: ${fmtHf(newHf)} (< 1.0 -> підлягає ліквідації)`);
} finally {
  await connection.close();
}
