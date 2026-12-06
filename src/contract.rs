use cosmwasm_std::{
    entry_point, to_json_binary, Binary, Deps, DepsMut, Env, MessageInfo, Response, StdResult,
};

use crate::error::ContractError;
use crate::msg::{ExecuteMsg, InstantiateMsg, QueryMsg};
use crate::state::{PollState, ADMIN, STATE, VOTERS};

#[entry_point]
pub fn instantiate(
    deps: DepsMut,
    _env: Env,
    _info: MessageInfo,
    msg: InstantiateMsg,
) -> Result<Response, ContractError> {
    let admin = deps.api.addr_validate(&msg.admin)?;
    let state = PollState {
        yes_votes: 0,
        no_votes: 0,
    };

    STATE.save(deps.storage, &state)?;
    ADMIN.save(deps.storage, &admin)?;

    Ok(Response::new()
        .add_attribute("action", "instantiate")
        .add_attribute("admin", admin))
}

#[entry_point]
pub fn execute(
    deps: DepsMut,
    _env: Env,
    info: MessageInfo,
    msg: ExecuteMsg,
) -> Result<Response, ContractError> {
    match msg {
        ExecuteMsg::Vote { choice } => try_vote(deps, info, choice),
        ExecuteMsg::Reset {} => try_reset(deps, info),
    }
}

fn try_vote(deps: DepsMut, info: MessageInfo, choice: String) -> Result<Response, ContractError> {
    if VOTERS
        .may_load(deps.storage, &info.sender)?
        .unwrap_or(false)
    {
        return Err(ContractError::AlreadyVoted {});
    }

    if choice != "yes" && choice != "no" {
        return Err(ContractError::InvalidChoice { choice });
    }

    STATE.update(deps.storage, |mut state| -> StdResult<_> {
        match choice.as_str() {
            "yes" => state.yes_votes += 1,
            "no" => state.no_votes += 1,
            _ => unreachable!(),
        }
        Ok(state)
    })?;

    VOTERS.save(deps.storage, &info.sender, &true)?;

    Ok(Response::new()
        .add_attribute("action", "vote")
        .add_attribute("voter", info.sender)
        .add_attribute("choice", choice))
}

fn try_reset(deps: DepsMut, info: MessageInfo) -> Result<Response, ContractError> {
    let admin = ADMIN.load(deps.storage)?;
    if info.sender != admin {
        return Err(ContractError::Unauthorized {});
    }

    STATE.save(
        deps.storage,
        &PollState {
            yes_votes: 0,
            no_votes: 0,
        },
    )?;
    VOTERS.clear(deps.storage);

    Ok(Response::new()
        .add_attribute("action", "reset")
        .add_attribute("admin", info.sender))
}

#[entry_point]
pub fn query(deps: Deps, _env: Env, msg: QueryMsg) -> StdResult<Binary> {
    match msg {
        QueryMsg::GetResult {} => to_json_binary(&STATE.load(deps.storage)?),
        QueryMsg::GetAdmin {} => to_json_binary(&ADMIN.load(deps.storage)?),
        QueryMsg::HasVoted { address } => {
            let addr = deps.api.addr_validate(&address)?;
            let voted = VOTERS.may_load(deps.storage, &addr)?.unwrap_or(false);
            to_json_binary(&voted)
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use cosmwasm_std::testing::{mock_dependencies, mock_env, mock_info};
    use cosmwasm_std::{from_json, Addr};

    #[test]
    fn proper_voting() {
        let mut deps = mock_dependencies();

        let msg = InstantiateMsg {
            admin: "admin".to_string(),
        };
        let info = mock_info("creator", &[]);
        let res = instantiate(deps.as_mut(), mock_env(), info, msg).unwrap();
        assert_eq!(0, res.messages.len());

        let admin_res: Addr =
            from_json(&query(deps.as_ref(), mock_env(), QueryMsg::GetAdmin {}).unwrap()).unwrap();
        assert_eq!(Addr::unchecked("admin"), admin_res);

        let info = mock_info("voter1", &[]);
        execute(
            deps.as_mut(),
            mock_env(),
            info,
            ExecuteMsg::Vote {
                choice: "yes".to_string(),
            },
        )
        .unwrap();

        let info = mock_info("voter2", &[]);
        execute(
            deps.as_mut(),
            mock_env(),
            info,
            ExecuteMsg::Vote {
                choice: "no".to_string(),
            },
        )
        .unwrap();

        let value: PollState =
            from_json(&query(deps.as_ref(), mock_env(), QueryMsg::GetResult {}).unwrap()).unwrap();
        let voter1_voted: bool = from_json(
            &query(
                deps.as_ref(),
                mock_env(),
                QueryMsg::HasVoted {
                    address: "voter1".to_string(),
                },
            )
            .unwrap(),
        )
        .unwrap();

        println!(
            "[proper_voting] admin={}, yes={}, no={}, voter1_voted={}",
            admin_res, value.yes_votes, value.no_votes, voter1_voted
        );

        assert_eq!(1, value.yes_votes);
        assert_eq!(1, value.no_votes);
        assert!(voter1_voted);
    }

    #[test]
    fn prevent_double_voting() {
        let mut deps = mock_dependencies();
        instantiate(
            deps.as_mut(),
            mock_env(),
            mock_info("creator", &[]),
            InstantiateMsg {
                admin: "admin".to_string(),
            },
        )
        .unwrap();

        execute(
            deps.as_mut(),
            mock_env(),
            mock_info("voter1", &[]),
            ExecuteMsg::Vote {
                choice: "yes".to_string(),
            },
        )
        .unwrap();

        let err = execute(
            deps.as_mut(),
            mock_env(),
            mock_info("voter1", &[]),
            ExecuteMsg::Vote {
                choice: "no".to_string(),
            },
        )
        .unwrap_err();
        println!("[prevent_double_voting] second attempt error: {err}");
        assert_eq!(ContractError::AlreadyVoted {}, err);

        let value: PollState =
            from_json(&query(deps.as_ref(), mock_env(), QueryMsg::GetResult {}).unwrap()).unwrap();
        assert_eq!(1, value.yes_votes);
        assert_eq!(0, value.no_votes);
    }

    #[test]
    fn reject_invalid_choice() {
        let mut deps = mock_dependencies();
        instantiate(
            deps.as_mut(),
            mock_env(),
            mock_info("creator", &[]),
            InstantiateMsg {
                admin: "admin".to_string(),
            },
        )
        .unwrap();

        let err = execute(
            deps.as_mut(),
            mock_env(),
            mock_info("voter1", &[]),
            ExecuteMsg::Vote {
                choice: "maybe".to_string(),
            },
        )
        .unwrap_err();
        println!("[reject_invalid_choice] error: {err}");
        assert_eq!(
            ContractError::InvalidChoice {
                choice: "maybe".to_string()
            },
            err
        );

        // An invalid choice must not block the sender from casting a valid vote afterward.
        execute(
            deps.as_mut(),
            mock_env(),
            mock_info("voter1", &[]),
            ExecuteMsg::Vote {
                choice: "yes".to_string(),
            },
        )
        .unwrap();

        let value: PollState =
            from_json(&query(deps.as_ref(), mock_env(), QueryMsg::GetResult {}).unwrap()).unwrap();
        assert_eq!(1, value.yes_votes);
    }

    #[test]
    fn admin_only_reset_clears_votes_and_voters() {
        let mut deps = mock_dependencies();
        instantiate(
            deps.as_mut(),
            mock_env(),
            mock_info("creator", &[]),
            InstantiateMsg {
                admin: "admin".to_string(),
            },
        )
        .unwrap();

        execute(
            deps.as_mut(),
            mock_env(),
            mock_info("voter1", &[]),
            ExecuteMsg::Vote {
                choice: "yes".to_string(),
            },
        )
        .unwrap();

        let err = execute(
            deps.as_mut(),
            mock_env(),
            mock_info("stranger", &[]),
            ExecuteMsg::Reset {},
        )
        .unwrap_err();
        println!("[admin_only_reset] unauthorized caller error: {err}");
        assert_eq!(ContractError::Unauthorized {}, err);

        execute(
            deps.as_mut(),
            mock_env(),
            mock_info("admin", &[]),
            ExecuteMsg::Reset {},
        )
        .unwrap();

        let reset_state: PollState =
            from_json(&query(deps.as_ref(), mock_env(), QueryMsg::GetResult {}).unwrap()).unwrap();
        let voter1_after_reset: bool = from_json(
            &query(
                deps.as_ref(),
                mock_env(),
                QueryMsg::HasVoted {
                    address: "voter1".to_string(),
                },
            )
            .unwrap(),
        )
        .unwrap();
        println!(
            "[admin_only_reset] after reset: yes={}, no={}, voter1_voted={}",
            reset_state.yes_votes, reset_state.no_votes, voter1_after_reset
        );
        assert_eq!(0, reset_state.yes_votes);
        assert_eq!(0, reset_state.no_votes);
        assert!(!voter1_after_reset);

        // Previous voters can participate again once the poll is reset.
        execute(
            deps.as_mut(),
            mock_env(),
            mock_info("voter1", &[]),
            ExecuteMsg::Vote {
                choice: "no".to_string(),
            },
        )
        .unwrap();

        let new_round: PollState =
            from_json(&query(deps.as_ref(), mock_env(), QueryMsg::GetResult {}).unwrap()).unwrap();
        assert_eq!(0, new_round.yes_votes);
        assert_eq!(1, new_round.no_votes);
    }
}
