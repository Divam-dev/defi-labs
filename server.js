import express from "express";
import { DatabaseSync } from "node:sqlite";
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";
import { Contract, JsonRpcProvider, formatUnits, getAddress, isAddress } from "ethers";

const abi = [
  "event Swap(address indexed trader, uint256 amountIn, uint256 amountOut)",
  "function tokenA() view returns (address)",
  "function tokenB() view returns (address)"
];

export async function createBackend(config) {
  if (!isAddress(config.poolAddress)) throw Error("Pool address is not set in config.json. Run npm.cmd run deploy first.");
  if (!Number.isSafeInteger(config.startBlock) || config.startBlock < 0) throw Error("Invalid startBlock");
  const provider = new JsonRpcProvider(config.rpcUrl, undefined, { cacheTimeout: -1 });
  const network = await provider.getNetwork();
  if (Number(network.chainId) !== config.chainId) throw Error("Wrong RPC chain ID");
  if (await provider.getCode(config.poolAddress) === "0x") throw Error("Pool not deployed on this RPC network");
  const pool = new Contract(config.poolAddress, abi, provider);
  const tokenAbi = ["function decimals() view returns (uint8)", "function symbol() view returns (string)"];
  const a = new Contract(await pool.tokenA(), tokenAbi, provider);
  const b = new Contract(await pool.tokenB(), tokenAbi, provider);
  const [decimalsA, decimalsB, symbolA, symbolB] = await Promise.all([a.decimals(), b.decimals(), a.symbol(), b.symbol()]);
  const db = new DatabaseSync(config.database);
  db.exec(`CREATE TABLE IF NOT EXISTS swaps (
    transactionHash TEXT NOT NULL, logIndex INTEGER NOT NULL,
    blockNumber INTEGER NOT NULL, trader TEXT NOT NULL,
    amountIn TEXT NOT NULL, amountOut TEXT NOT NULL,
    PRIMARY KEY (transactionHash, logIndex));
    CREATE INDEX IF NOT EXISTS swaps_trader ON swaps(trader);
    CREATE TABLE IF NOT EXISTS state (key TEXT PRIMARY KEY, value TEXT NOT NULL);`);
  const getState = key => db.prepare("SELECT value FROM state WHERE key = ?").get(key)?.value;
  const setState = (key, value) => db.prepare("INSERT OR REPLACE INTO state VALUES (?, ?)").run(key, String(value));
  const context = `${network.chainId}:${config.poolAddress.toLowerCase()}:${config.startBlock}`;
  if (getState("context") && getState("context") !== context) throw Error("Use a new database filename for a different pool");
  setState("context", context);
  let nextBlock = Number(getState("nextBlock") ?? config.startBlock);
  let lastError = null;
  let lastSuccess = null;
  const insert = db.prepare("INSERT OR IGNORE INTO swaps VALUES (?, ?, ?, ?, ?, ?)");

  async function poll() {
    try {
      const latest = await provider.getBlockNumber();
      const savedHash = getState("blockHash");
      if (savedHash && (await provider.getBlock(nextBlock - 1))?.hash !== savedHash) {
        throw Error("Chain reset/reorg: stop backend and use a new database filename");
      }
      while (nextBlock <= latest) {
        const end = Math.min(nextBlock + 999, latest);
        const events = await pool.queryFilter(pool.filters.Swap(), nextBlock, end);
        const block = await provider.getBlock(end);
        db.exec("BEGIN");
        try {
          for (const event of events) {
            insert.run(event.transactionHash, event.index, event.blockNumber,
              event.args.trader.toLowerCase(), event.args.amountIn.toString(), event.args.amountOut.toString());
          }
          setState("nextBlock", end + 1);
          setState("blockHash", block.hash);
          db.exec("COMMIT");
        } catch (error) { db.exec("ROLLBACK"); throw error; }
        nextBlock = end + 1;
        for (const event of events) {
          console.log(
            `[Swap] Блок: ${event.blockNumber} | Хеш: ${event.transactionHash}\n` +
            `       Трейдер: ${event.args.trader}\n` +
            `       Віддав: ${formatUnits(event.args.amountIn, decimalsA)} ${symbolA} | Отримав: ${formatUnits(event.args.amountOut, decimalsB)} ${symbolB}`
          );
        }
      }
      lastError = null;
      lastSuccess = new Date().toISOString();
    } catch (error) { lastError = error.message; throw error; }
  }

  const app = express();
  app.use((req, res, next) => {
    res.setHeader("Access-Control-Allow-Origin", "*");
    res.setHeader("Access-Control-Allow-Methods", "GET, OPTIONS");
    res.setHeader("Access-Control-Allow-Headers", "Content-Type");
    if (req.method === "OPTIONS") return res.sendStatus(204);
    next();
  });
  app.get("/api/status", (_req, res) => res.json({
    chainId: config.chainId, poolAddress: getAddress(config.poolAddress),
    symbolA, symbolB, nextBlock, lastSuccess, error: lastError
  }));
  app.get("/api/swaps", (req, res) => {
    const trader = req.query.trader;
    if (typeof trader !== "string" || !isAddress(trader)) return res.status(400).json({ error: "Invalid trader address" });
    const rows = db.prepare("SELECT * FROM swaps WHERE trader = ? ORDER BY blockNumber DESC, logIndex DESC")
      .all(trader.toLowerCase());
    res.json(rows.map(row => ({ ...row,
      amountInRaw: row.amountIn, amountOutRaw: row.amountOut,
      amountIn: formatUnits(row.amountIn, decimalsA), amountOut: formatUnits(row.amountOut, decimalsB)
    })));
  });
  return { app, poll, close: () => { db.close(); provider.destroy(); } };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const config = JSON.parse(readFileSync(new URL("./config.json", import.meta.url), "utf8"));
  const backend = await createBackend(config);
  backend.app.listen(config.port, "127.0.0.1", () => {
    console.log("=== Web3 Indexer & REST API ===");
    console.log("RPC URL:", config.rpcUrl);
    console.log("Chain ID:", config.chainId);
    console.log("Pool Address:", getAddress(config.poolAddress));
    console.log("SQLite DB:", config.database);
    console.log(`API: http://127.0.0.1:${config.port}/api/status`);
    console.log("Слухаємо події Swap...");
  });

  while (true) {
    await backend.poll().catch(error => console.error(error.message));
    await new Promise(resolve => setTimeout(resolve, 2000));
  }
}
