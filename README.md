# Лабораторна робота №8 — Layer 2 та Chainlink CCIP

Проєкт демонструє розгортання смарт-контрактів у мережах **Ethereum Sepolia (L1)** та **Arbitrum Sepolia (L2)** і міжмережеву передачу повідомлень через протокол **Chainlink CCIP**.

## Контракти
- `contracts/CrossChainMessenger.sol` — розгортається в Ethereum Sepolia (L1), оплачує комісію в токені LINK та надсилає текстове повідомлення через CCIP Router.
- `contracts/CrossChainReceiver.sol` — розгортається в Arbitrum Sepolia (L2), приймає повідомлення від L2 CCIP Router і зберігає історію отриманого повідомлення.

## Команди

```powershell
npm.cmd install
npm.cmd run compile
npm.cmd run deploy
npm.cmd run send
npm.cmd run check
```
