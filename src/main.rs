mod merkle;

use serde::{Deserialize, Serialize};
use std::time::{SystemTime, UNIX_EPOCH};

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Transaction {
    pub sender: String,
    pub receiver: String,
    pub amount: f64,
}

impl Transaction {
    pub fn new(sender: &str, receiver: &str, amount: f64) -> Self {
        Self {
            sender: sender.to_string(),
            receiver: receiver.to_string(),
            amount,
        }
    }

    /// Serializes the transaction to canonical JSON using serde_json.
    pub fn to_json(&self) -> String {
        serde_json::to_string(self).expect("transaction JSON serialization failed")
    }

    /// Computes SHA-256 digest over the serialized JSON representation.
    pub fn calculate_hash(&self) -> String {
        merkle::sha256_hex(self.to_json().as_bytes())
    }
}

#[derive(Debug, Clone, Serialize)]
pub struct Block {
    pub index: u64,
    pub timestamp: u64,
    pub transactions: Vec<Transaction>,
    pub prev_block_hash: String,
    pub merkle_root: String,
    pub hash: String,
}

impl Block {
    pub fn new(index: u64, transactions: Vec<Transaction>, prev_block_hash: String) -> Self {
        let timestamp = current_timestamp();
        let tx_hashes: Vec<String> = transactions
            .iter()
            .map(Transaction::calculate_hash)
            .collect();
        let merkle_root = merkle::calculate_merkle_root(tx_hashes);
        let hash = Self::compute_hash(index, timestamp, &prev_block_hash, &merkle_root);

        Self {
            index,
            timestamp,
            transactions,
            prev_block_hash,
            merkle_root,
            hash,
        }
    }

    pub fn compute_hash(
        index: u64,
        timestamp: u64,
        prev_block_hash: &str,
        merkle_root: &str,
    ) -> String {
        let header = format!("{index}{timestamp}{prev_block_hash}{merkle_root}");
        merkle::sha256_hex(header.as_bytes())
    }

    pub fn calculate_block_hash(&self) -> String {
        Self::compute_hash(
            self.index,
            self.timestamp,
            &self.prev_block_hash,
            &self.merkle_root,
        )
    }

    pub fn recompute_merkle_root(&self) -> String {
        let tx_hashes: Vec<String> = self
            .transactions
            .iter()
            .map(Transaction::calculate_hash)
            .collect();
        merkle::calculate_merkle_root(tx_hashes)
    }
}

pub struct Blockchain {
    pub blocks: Vec<Block>,
}

impl Blockchain {
    pub fn new(genesis_transactions: Vec<Transaction>) -> Self {
        let genesis = Block::new(0, genesis_transactions, "0".repeat(64));
        Self {
            blocks: vec![genesis],
        }
    }

    pub fn add_block(&mut self, transactions: Vec<Transaction>) {
        let (index, prev_hash) = match self.blocks.last() {
            Some(last) => (last.index + 1, last.hash.clone()),
            None => (0, "0".repeat(64)),
        };
        self.blocks.push(Block::new(index, transactions, prev_hash));
    }

    pub fn is_valid(&self) -> bool {
        if self.blocks.is_empty() {
            return false;
        }
        for (i, block) in self.blocks.iter().enumerate() {
            if block.index != i as u64 {
                return false;
            }
            if block.recompute_merkle_root() != block.merkle_root {
                return false;
            }
            if block.calculate_block_hash() != block.hash {
                return false;
            }
            if i == 0 {
                if block.prev_block_hash != "0".repeat(64) {
                    return false;
                }
            } else if block.prev_block_hash != self.blocks[i - 1].hash {
                return false;
            }
        }
        true
    }
}

/// Generates a Merkle inclusion proof for the transaction at target_tx_index.
pub fn generate_proof(transactions: &[Transaction], target_tx_index: usize) -> Vec<String> {
    let tx_hashes: Vec<String> = transactions
        .iter()
        .map(Transaction::calculate_hash)
        .collect();
    merkle::generate_proof(&tx_hashes, target_tx_index)
}

/// Verifies a Merkle inclusion proof against the expected Merkle root.
pub fn verify_proof(tx_hash: &str, proof: Vec<String>, merkle_root: &str) -> bool {
    merkle::verify_proof(tx_hash, &proof, merkle_root)
}

fn current_timestamp() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .expect("system clock moved before UNIX epoch")
        .as_secs()
}

fn sample_genesis_transactions() -> Vec<Transaction> {
    vec![
        Transaction::new("Alice", "Bob", 50.0),
        Transaction::new("Bob", "Charlie", 25.5),
        Transaction::new("Charlie", "Dave", 12.75),
        Transaction::new("Dave", "Eve", 7.25),
        Transaction::new("Eve", "Frank", 3.5),
    ]
}

fn main() {
    let block0_txs = sample_genesis_transactions();

    println!("=== Step 1: Serde JSON Serialization & SHA-256 Hashes ===");
    for (i, tx) in block0_txs.iter().enumerate() {
        println!("tx[{i}] JSON: {}", tx.to_json());
        println!("      Hash: {}", tx.calculate_hash());
    }

    println!("\n=== Step 2: Blockchain & Merkle Root Construction ===");
    let mut chain = Blockchain::new(block0_txs);
    chain.add_block(vec![
        Transaction::new("Frank", "Alice", 1.75),
        Transaction::new("Alice", "Grace", 9.25),
    ]);

    for block in &chain.blocks {
        println!(
            "Block #{} | txs: {} | timestamp: {}",
            block.index,
            block.transactions.len(),
            block.timestamp
        );
        println!("  prev_hash  : {}", block.prev_block_hash);
        println!("  merkle_root: {}", block.merkle_root);
        println!("  block_hash : {}", block.hash);
    }
    println!("Blockchain valid: {}", chain.is_valid());

    println!("\n=== Step 3: Merkle Proof Generation & SPV Verification ===");
    let block0 = &chain.blocks[0];
    let target_idx = 2;
    let target_tx = &block0.transactions[target_idx];
    let target_hash = target_tx.calculate_hash();
    let proof = generate_proof(&block0.transactions, target_idx);

    println!("Target tx[{target_idx}]: {}", target_tx.to_json());
    println!("Target hash  : {target_hash}");
    println!("Merkle root  : {}", block0.merkle_root);
    println!("Proof path ({} steps):", proof.len());
    for (step_idx, item) in proof.iter().enumerate() {
        println!("  [{step_idx}] {item}");
    }

    let valid_original = verify_proof(&target_hash, proof.clone(), &block0.merkle_root);
    println!(
        "Verify original tx: {valid_original} ({})",
        if valid_original { "PASS" } else { "FAIL" }
    );

    let mut tampered_tx = target_tx.clone();
    tampered_tx.amount = 9999.0;
    let tampered_hash = tampered_tx.calculate_hash();
    let valid_tampered = verify_proof(&tampered_hash, proof, &block0.merkle_root);
    println!("Tampered tx  : {}", tampered_tx.to_json());
    println!(
        "Verify tampered tx: {valid_tampered} ({})",
        if valid_tampered {
            "UNEXPECTED PASS"
        } else {
            "TAMPER DETECTED"
        }
    );

    println!("\n=== Step 4: Blockchain Immutability Check ===");
    println!("Initial chain valid: {}", chain.is_valid());
    chain.blocks[0].transactions[1].amount = 999.0;
    let valid_after_tamper = chain.is_valid();
    println!(
        "After mutating Block #0 tx[1]: chain valid = {valid_after_tamper} ({})",
        if valid_after_tamper {
            "UNEXPECTED PASS"
        } else {
            "TAMPER DETECTED"
        }
    );
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn test_serde_transaction_hash_changes_on_mutation() {
        let tx = Transaction::new("Alice", "Bob", 50.0);
        assert_eq!(
            tx.to_json(),
            r#"{"sender":"Alice","receiver":"Bob","amount":50.0}"#
        );

        let mut modified = tx.clone();
        modified.amount = 50.01;
        assert_ne!(tx.calculate_hash(), modified.calculate_hash());
    }

    #[test]
    fn test_merkle_proof_all_indices_odd_and_even() {
        let sample = sample_genesis_transactions();
        for count in 1..=sample.len() {
            let txs = sample[..count].to_vec();
            let hashes: Vec<String> = txs.iter().map(Transaction::calculate_hash).collect();
            let root = merkle::calculate_merkle_root(hashes.clone());

            for (idx, tx_hash) in hashes.iter().enumerate() {
                let proof = generate_proof(&txs, idx);
                assert!(
                    verify_proof(tx_hash, proof.clone(), &root),
                    "valid proof failed for count={count}, idx={idx}"
                );

                let wrong_hash = merkle::sha256_hex(b"forged_tx");
                assert!(
                    !verify_proof(&wrong_hash, proof, &root),
                    "forged tx unexpectedly passed for count={count}, idx={idx}"
                );
            }
        }
    }

    #[test]
    fn test_blockchain_immutability() {
        let mut chain = Blockchain::new(sample_genesis_transactions());
        chain.add_block(vec![Transaction::new("Frank", "Alice", 1.75)]);
        assert!(chain.is_valid());

        chain.blocks[0].transactions[0].amount = 1000.0;
        assert!(!chain.is_valid());
    }
}
