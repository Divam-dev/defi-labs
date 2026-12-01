import assert from "node:assert/strict";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { artifacts } from "hardhat";
import { Contract, ZeroAddress, formatEther, parseEther } from "ethers";
import { DEPLOYMENT_URL, connectSepolia, sendTx, txUrl, waitUntil } from "./sepolia.js";

if (!existsSync(DEPLOYMENT_URL)) throw new Error("Спочатку виконайте: npm.cmd run deploy");
const deployment = JSON.parse(readFileSync(DEPLOYMENT_URL, "utf8"));
const { provider, wallet, address } = await connectSepolia();

try {
  assert.equal(address.toLowerCase(), deployment.deployer.toLowerCase(), "Невідповідність deployer");
  const tokenArt = await artifacts.readArtifact("AssetToken");
  const integratorArt = await artifacts.readArtifact("DefiIntegrator");

  const tokenA = new Contract(deployment.tokenA, tokenArt.abi, wallet);
  const tokenB = new Contract(deployment.tokenB, tokenArt.abi, wallet);
  const integrator = new Contract(deployment.integrator, integratorArt.abi, wallet);
  const router = new Contract(deployment.router, ["function getAmountsOut(uint256,address[]) view returns (uint256[])"], provider);
  const factory = new Contract(deployment.factory, ["function getPair(address,address) view returns (address)"], provider);
  const pairAbi = ["function token0() view returns (address)", "function getReserves() view returns (uint112,uint112,uint32)", "function balanceOf(address) view returns (uint256)"];

  const swapIn = parseEther("50");
  const deadline = async () => Number((await provider.getBlock("latest")).timestamp) + 300;
  const reserves = async pair => {
    const [r, t0] = await Promise.all([pair.getReserves(), pair.token0()]);
    return t0.toLowerCase() === deployment.tokenA.toLowerCase() ? [r[0], r[1]] : [r[1], r[0]];
  };

  let pairAddr = await factory.getPair(deployment.tokenA, deployment.tokenB);
  if (pairAddr === ZeroAddress) {
    console.log("=== Step 1: Approve ===");
    const [liqA, liqB] = [parseEther("1000"), parseEther("2000")];
    const txA = await sendTx(tokenA.approve(deployment.integrator, liqA + swapIn), "Approve 1050 MSC");
    const txB = await sendTx(tokenB.approve(deployment.integrator, liqB), "Approve 2000 MFT");
    await waitUntil(async () => (await tokenA.allowance(address, deployment.integrator)) >= liqA + swapIn && (await tokenB.allowance(address, deployment.integrator)) >= liqB, "allowance");
    console.log("Approve Txs:", txUrl(txA.hash), "|", txUrl(txB.hash));

    console.log("\n=== Step 2: Provide Liquidity ===");
    const liqTx = await sendTx(integrator.provideLiquidity(deployment.tokenA, deployment.tokenB, liqA, liqB, parseEther("990"), parseEther("1980"), await deadline()), "provideLiquidity(1000 MSC, 2000 MFT)");
    pairAddr = await waitUntil(async () => { const p = await factory.getPair(deployment.tokenA, deployment.tokenB); return p !== ZeroAddress ? p : null; }, "створення пулу");
    const pair = new Contract(pairAddr, pairAbi, provider);
    const [rA, rB] = await waitUntil(async () => { const [a, b] = await reserves(pair); return a > 0n && b > 0n ? [a, b] : null; }, "резерви");
    deployment.pair = pairAddr;
    writeFileSync(DEPLOYMENT_URL, `${JSON.stringify(deployment, null, 2)}\n`, "utf8");
    console.log("Pair:", pairAddr, "| Reserves:", `${formatEther(rA)} MSC / ${formatEther(rB)} MFT`);
    console.log("User LP:", formatEther(await pair.balanceOf(address)), "| Tx:", txUrl(liqTx.hash));
  } else {
    console.log("Existing Pair:", pairAddr);
    if (deployment.pair !== pairAddr) { deployment.pair = pairAddr; writeFileSync(DEPLOYMENT_URL, `${JSON.stringify(deployment, null, 2)}\n`, "utf8"); }
    if ((await tokenA.allowance(address, deployment.integrator)) < swapIn) {
      await sendTx(tokenA.approve(deployment.integrator, swapIn), "Approve 50 MSC");
      await waitUntil(async () => (await tokenA.allowance(address, deployment.integrator)) >= swapIn, "allowance MSC");
    }
  }

  console.log("\n=== Step 3: Swap 50 MSC -> MFT ===");
  const pair = new Contract(pairAddr, pairAbi, provider);
  const quote = (await router.getAmountsOut(swapIn, [deployment.tokenA, deployment.tokenB]))[1];
  const minOut = (quote * 99n) / 100n;
  const balBBefore = await tokenB.balanceOf(address);
  const gasOpt = { gasLimit: 1_000_000n };

  await integrator.swapTokens.staticCall(deployment.tokenA, deployment.tokenB, swapIn, minOut, await deadline(), gasOpt);
  const swapTx = await sendTx(integrator.swapTokens(deployment.tokenA, deployment.tokenB, swapIn, minOut, await deadline(), gasOpt), "swapTokens(50 MSC -> MFT)");
  await waitUntil(async () => (await tokenB.balanceOf(address)) > balBBefore, "баланс MFT");

  const [balBAfter, [rA, rB]] = await Promise.all([tokenB.balanceOf(address), reserves(pair)]);
  const received = balBAfter - balBBefore;
  assert.ok(received >= minOut, "Отримано менше ніж amountOutMin");
  console.log("Received:", formatEther(received), "MFT | Reserves:", `${formatEther(rA)} MSC / ${formatEther(rB)} MFT`);
  console.log("Tx:", txUrl(swapTx.hash));

  console.log("\n=== Step 4: Security Checks ===");
  const checks = await Promise.all([tokenA.balanceOf(deployment.integrator), tokenB.balanceOf(deployment.integrator), tokenA.allowance(deployment.integrator, deployment.router), tokenB.allowance(deployment.integrator, deployment.router)]);
  assert.deepEqual(checks, [0n, 0n, 0n, 0n], "Залишки або дозволи інтегратора не обнулені");
  console.log("Integrator balances & Router allowances: 0 (PASS)");
} finally {
  provider.destroy();
}
