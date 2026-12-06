use cosmwasm_schema::cw_serde;

#[cw_serde]
pub struct InstantiateMsg {
    pub admin: String,
}

#[cw_serde]
pub enum ExecuteMsg {
    Vote { choice: String },
    Reset {},
}

#[cw_serde]
pub enum QueryMsg {
    GetResult {},
    GetAdmin {},
    HasVoted { address: String },
}
