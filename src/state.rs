use cosmwasm_schema::cw_serde;
use cosmwasm_std::Addr;
use cw_storage_plus::{Item, Map};

#[cw_serde]
pub struct PollState {
    pub yes_votes: u64,
    pub no_votes: u64,
}

/// Persistent singleton storing vote counters.
pub const STATE: Item<PollState> = Item::new("poll_state");

/// Contract administrator allowed to reset poll counters.
pub const ADMIN: Item<Addr> = Item::new("admin");

/// Tracks whether an address has already voted in the current round.
pub const VOTERS: Map<&Addr, bool> = Map::new("voters");
