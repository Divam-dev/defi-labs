use sha2::{Digest, Sha256};

/// Computes the lowercase hexadecimal SHA-256 digest of raw bytes.
pub fn sha256_hex(data: &[u8]) -> String {
    let mut hasher = Sha256::new();
    hasher.update(data);
    hex::encode(hasher.finalize())
}

/// Concatenates left and right hex digests and hashes the pair with SHA-256.
pub fn hash_pair(left: &str, right: &str) -> String {
    sha256_hex(format!("{left}{right}").as_bytes())
}

/// Builds a Merkle tree bottom-up, duplicating the last hash on odd levels.
pub fn calculate_merkle_root(mut hashes: Vec<String>) -> String {
    if hashes.is_empty() {
        return String::new();
    }

    while hashes.len() > 1 {
        if hashes.len() % 2 != 0 {
            if let Some(last) = hashes.last().cloned() {
                hashes.push(last);
            }
        }
        hashes = hashes
            .chunks(2)
            .map(|pair| hash_pair(&pair[0], &pair[1]))
            .collect();
    }

    hashes.into_iter().next().unwrap_or_default()
}

/// Generates a directional sibling proof ("L:<hash>" or "R:<hash>") for a leaf.
pub fn generate_proof(tx_hashes: &[String], target_index: usize) -> Vec<String> {
    if tx_hashes.is_empty() || target_index >= tx_hashes.len() {
        return Vec::new();
    }

    let mut level = tx_hashes.to_vec();
    let mut idx = target_index;
    let mut proof = Vec::new();

    while level.len() > 1 {
        if level.len() % 2 != 0 {
            if let Some(last) = level.last().cloned() {
                level.push(last);
            }
        }

        let sibling_idx = if idx % 2 == 0 { idx + 1 } else { idx - 1 };
        let side = if idx % 2 == 0 { "R:" } else { "L:" };
        proof.push(format!("{side}{}", level[sibling_idx]));

        level = level
            .chunks(2)
            .map(|pair| hash_pair(&pair[0], &pair[1]))
            .collect();
        idx /= 2;
    }

    proof
}

/// Verifies a Merkle proof by folding directional sibling hashes up to the root.
pub fn verify_proof(tx_hash: &str, proof: &[String], merkle_root: &str) -> bool {
    if tx_hash.is_empty() || merkle_root.is_empty() {
        return false;
    }

    let mut current = tx_hash.to_string();
    for step in proof {
        current = if let Some(sibling) = step.strip_prefix("L:") {
            hash_pair(sibling, &current)
        } else if let Some(sibling) = step.strip_prefix("R:") {
            hash_pair(&current, sibling)
        } else {
            return false;
        };
    }

    current == merkle_root
}
