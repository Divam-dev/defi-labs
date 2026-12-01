import React, { useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { BrowserProvider, getAddress, isAddress } from "ethers";
import "./style.css";

function App() {
  const [account, setAccount] = useState("");
  const [chain, setChain] = useState(null);
  const [history, setHistory] = useState([]);
  const [status, setStatus] = useState(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [revision, setRevision] = useState(0);

  async function connect() {
    if (!window.ethereum) return setError("Відкрий сторінку у браузері з MetaMask.");
    setBusy(true); setError("");
    try {
      const provider = new BrowserProvider(window.ethereum);
      const accounts = await provider.send("eth_requestAccounts", []);
      setAccount(accounts[0] ? getAddress(accounts[0]) : "");
      setChain(Number((await provider.getNetwork()).chainId));
    } catch (e) { setError(e.message); }
    finally { setBusy(false); }
  }

  async function switchNetwork() {
    if (!window.ethereum || !status) return;
    setBusy(true); setError("");
    const chainIdHex = `0x${status.chainId.toString(16)}`;
    try {
      await window.ethereum.request({
        method: "wallet_switchEthereumChain",
        params: [{ chainId: chainIdHex }],
      });
      setChain(status.chainId);
    } catch (e) {
      if (e?.code === 4902 || e?.data?.originalError?.code === 4902) {
        try {
          await window.ethereum.request({
            method: "wallet_addEthereumChain",
            params: [{
              chainId: chainIdHex,
              chainName: "Hardhat Local",
              rpcUrls: ["http://127.0.0.1:8545"],
              nativeCurrency: { name: "Ether", symbol: "ETH", decimals: 18 },
            }],
          });
          setChain(status.chainId);
        } catch (addErr) { setError(addErr.message); }
      } else {
        setError(e.message);
      }
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    if (!window.ethereum) return;
    const accountsChanged = accounts => { setAccount(accounts[0] ? getAddress(accounts[0]) : ""); setHistory([]); };
    const chainChanged = value => { setChain(Number(value)); setHistory([]); };
    window.ethereum.on("accountsChanged", accountsChanged);
    window.ethereum.on("chainChanged", chainChanged);
    return () => {
      window.ethereum.removeListener("accountsChanged", accountsChanged);
      window.ethereum.removeListener("chainChanged", chainChanged);
    };
  }, []);

  useEffect(() => {
    let active = true;
    async function load() {
      try {
        const infoResponse = await fetch("/api/status");
        if (!infoResponse.ok) throw Error("Бекенд недоступний. Запусти npm.cmd run backend.");
        const info = await infoResponse.json();
        if (!active) return;
        setStatus(info);
        if (info.error) throw Error(info.error);
        if (!account) return;
        if (chain !== info.chainId) throw Error(`У MetaMask вибери мережу з Chain ID ${info.chainId}.`);
        if (!isAddress(account)) throw Error("Некоректна адреса гаманця.");
        const response = await fetch(`/api/swaps?trader=${encodeURIComponent(account)}`);
        if (!response.ok) throw Error("Не вдалося завантажити історію.");
        const rows = await response.json();
        if (active) { setHistory(rows); setError(""); }
      } catch (e) { if (active) { setError(e.message); setHistory([]); } }
    }
    load();
    const timer = setInterval(load, 3000);
    return () => { active = false; clearInterval(timer); };
  }, [account, chain, revision]);

  return <main>
    <p className="eyebrow">ЛАБОРАТОРНА РОБОТА 3 · HARDHAT + WEB3</p>
    <h1>Історія обмінів</h1>
    <p>Події Swap контракту DexPool (Hardhat) індексуються у SQLite та завантажуються через REST API.</p>
    <div className="actions">
      <button onClick={connect} disabled={busy}>{busy ? "Підключення…" : account ? "Оновити підключення" : "Підключити MetaMask"}</button>
      <button className="secondary" onClick={() => setRevision(revision + 1)}>Оновити історію</button>
      {account && status && chain !== status.chainId && (
        <button className="secondary" onClick={switchNetwork} disabled={busy}>
          Перемкнути на Hardhat Local ({status.chainId})
        </button>
      )}
    </div>
    {account && <p className="address">Гаманець: <code>{account}</code></p>}
    {status && <p className="address">Пул: <code>{status.poolAddress}</code> · Мережа {status.chainId}</p>}
    {error && <p role="alert" className="error">{error}</p>}
    <div className="table-wrap"><table>
      <thead><tr><th>Блок</th><th>Хеш транзакції</th><th>Віддано {status?.symbolA}</th><th>Отримано {status?.symbolB}</th></tr></thead>
      <tbody>{history.map(swap => <tr key={`${swap.transactionHash}:${swap.logIndex}`}>
        <td>{swap.blockNumber}</td><td className="hash">{swap.transactionHash}</td>
        <td>{swap.amountIn}</td><td>{swap.amountOut}</td>
      </tr>)}{!history.length && <tr><td colSpan="4" className="empty">{account ? "Записів немає. Виконай обмін через Hardhat (npm.cmd run swap) та дочекайся індексації." : "Підключи гаманець, щоб переглянути його обміни."}</td></tr>}</tbody>
    </table></div>
    <p className="footnote">Суми показано в токенах. Автоматичне оновлення кожні 3 секунди.</p>
  </main>;
}

createRoot(document.getElementById("root")).render(<App />);
