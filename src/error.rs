use cosmwasm_std::StdError;
use std::fmt;

/// Custom contract errors for voting validation and admin authorization.
#[derive(Debug, PartialEq)]
pub enum ContractError {
    Std(StdError),
    Unauthorized {},
    AlreadyVoted {},
    InvalidChoice { choice: String },
}

impl fmt::Display for ContractError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            ContractError::Std(err) => write!(f, "{err}"),
            ContractError::Unauthorized {} => {
                write!(f, "Unauthorized: only admin can perform this action")
            }
            ContractError::AlreadyVoted {} => {
                write!(f, "Already voted: address has already cast a vote")
            }
            ContractError::InvalidChoice { choice } => {
                write!(f, "Invalid choice '{choice}': expected 'yes' or 'no'")
            }
        }
    }
}

impl std::error::Error for ContractError {}

impl From<StdError> for ContractError {
    fn from(err: StdError) -> Self {
        ContractError::Std(err)
    }
}
