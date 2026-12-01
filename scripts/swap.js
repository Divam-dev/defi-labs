import { artifacts, network } from "hardhat";
import { Contract, JsonRpcProvider, formatEther, isAddress, parseEther } from "ethers";
import { existsSync, readFileSync } from "node:fs";

const configUrl = new URL("../config.json", import.meta.url);
if (!existsSync(configUrl)) {
  throw new Error("Спочатку розгорніть контракти командою: npm.cmd run deploy");
}

const config = JSON.parse(readFileSync(configUrl, "utf8"));
if (!isAddress(config.poolAddress) || !isAddress(config.tokenAAddress) || !isAddress(config.tokenBAddress)) {
  throw new Error("Спочатку розгорніть контракти командою: npm.cmd run deploy");
}

const connection = await network.create();
let provider;

try {
  if (connection.networkConfig.type !== "http") {
    throw new Error("Run with --network localhost (npm.cmd run swap)");
  }

  const rpcUrl = await connection.networkConfig.url.getUrl();
  provider = new JsonRpcProvider(rpcUrl, undefined, { cacheTimeout: -1 });

  if ((await provider.getCode(config.poolAddress)) === "0x") {
    throw new Error(
      "Контракт пулу не знайдено в мережі. Переконайтеся, що hardhat node працює, і виконайте npm.cmd run deploy"
    );
  }

  const tokenArtifact = await artifacts.readArtifact("AssetToken");
  const poolArtifact = await artifacts.readArtifact("DexPool");

  const trader0 = await provider.getSigner(0);
  const trader1 = await provider.getSigner(1);
  const trader0Addr = await trader0.getAddress();
  const trader1Addr = await trader1.getAddress();

  const tokenA = new Contract(config.tokenAAddress, tokenArtifact.abi, provider);
  const pool = new Contract(config.poolAddress, poolArtifact.abi, provider);

  await (await tokenA.connect(trader0).approve(config.poolAddress, parseEther("200"))).wait();
  await (await tokenA.connect(trader1).approve(config.poolAddress, parseEther("25"))).wait();

  const trades = [
    { index: 1, label: "Account #0", signer: trader0, address: trader0Addr, amount: "50" },
    { index: 2, label: "Account #0", signer: trader0, address: trader0Addr, amount: "50" },
    { index: 3, label: "Account #0", signer: trader0, address: trader0Addr, amount: "100" },
    { index: 4, label: "Account #1", signer: trader1, address: trader1Addr, amount: "25" },
  ];

  console.log("=== Executing Test Swaps on Hardhat ===");
  console.log("Pool:", config.poolAddress);

  for (const trade of trades) {
    const amountIn = parseEther(trade.amount);
    const feeBps = await pool.getFeeBps(amountIn);
    const quotedOut = await pool.getAmountOut(amountIn);

    const tx = await pool.connect(trade.signer).swapAforB(amountIn, quotedOut);
    const receipt = await tx.wait();

    const poolLog = receipt.logs.find(
      log => log.address.toLowerCase() === config.poolAddress.toLowerCase()
    );
    const parsedSwap = poolLog ? pool.interface.parseLog(poolLog) : null;
    const reserveA = await pool.reserveA();
    const reserveB = await pool.reserveB();

    console.log(`\n--- Swap #${trade.index} (${trade.label}: ${trade.address}) ---`);
    console.log(`Block: ${receipt.blockNumber} | Tx: ${receipt.hash} | Fee: ${Number(feeBps) / 100}%`);
    if (parsedSwap) {
      console.log(
        `Swap event -> trader: ${parsedSwap.args.trader} | ` +
          `amountIn: ${formatEther(parsedSwap.args.amountIn)} MSC | ` +
          `amountOut: ${formatEther(parsedSwap.args.amountOut)} MFT (${parsedSwap.args.amountOut} wei) | ` +
          `topics: ${poolLog.topics.length}`
      );
    }
    console.log(`Updated reserves: ${formatEther(reserveA)} MSC / ${formatEther(reserveB)} MFT`);
  }
} finally {
  provider?.destroy();
  await connection.close();
}
