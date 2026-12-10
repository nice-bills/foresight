## Backtest against mainnet

- Transactions: 778 (22 not predicted)
- Judged: 756
- **Exactly right (outcome and error kind): 95 / 756 (12.6%)**
- Right about pass/fail: 566 / 756 (74.9%)

### Will-fail confusion matrix

| | mainnet failed | mainnet passed |
|---|---:|---:|
| **Foresight said fail** | 566 | 0 |
| **Foresight said pass** | 190 | 0 |

- Precision (fail calls that really failed): 566 / 566 (100.00%)
- Always-say-fail baseline on this corpus: 756 / 756 (100.00%) — compare the precision above with it
- Recall (failures caught): 566 / 756 (74.9%)
- False-alarm rate (successes called failures): 0 / 0 (n/a)

> No successful transaction was judged. Precision and the false-alarm rate describe the failed corpus only and are not evidence for a "will fail" claim; add a success-control corpus.

### Fork artifacts (right outcome, not skill)

These predictions failed for a reason the fork creates by construction. They are in the matrix but removed below.

| Artifact | Hits | Meaning |
|---|---:|---|
| deadline-passed-at-head | 189 | deadline or expiry passed at head |
| drifted-or-already-applied | 82 | state drift or the effect is already applied at head |
| govdao-member-swap | 1 | GovDAO member store swapped for local keys |

**Skill-only precision (artifact false alarms still in the denominator): 294 / 294 (100.00%); skill-only recall: 294 / 756 (38.9%).**
Exact error class, judged failures only: 95 / 294 (32.3%).

### Per class

`Right` = same outcome and class among judged predictions. `Artifact` = right outcome but a fork artifact, excluded from `Right`.

| What mainnet said | Right | Artifact | Total |
|---|---:|---:|---:|
| vesting-locked | 21 | 101 | 345 |
| out-of-gas | 38 | 146 | 290 |
| panic:send at least #ugnot for the bid, got #ugnot | 1 | 0 | 36 |
| storage-deposit | 0 | 11 | 29 |
| insufficient-coins | 13 | 0 | 15 |
| panic:nothing revealed | 12 | 1 | 13 |
| panic:[GNOSWAP-POOL-#] zero liquidity | 0 | 7 | 7 |
| panic:already paid out | 3 | 0 | 3 |
| panic:[GNOSWAP-POSITION-#] slippage failed || Price Slippage Check(amount#(#) >= amoun | 0 | 1 | 2 |
| panic:[GNOSWAP-ROUTER-#] transaction expired || transaction too old, now(#) > deadline | 0 | 2 | 2 |
| panic:access restricted: not moderator | 0 | 0 | 2 |
| panic:internal error | 2 | 0 | 2 |
| panic:Insufficient balance: # available, # needed. | 0 | 1 | 1 |
| panic:[GNOSWAP-ROUTER-#] insufficient balance for swap || token=gno.land/r/#/wbubble.B | 0 | 1 | 1 |
| panic:consensus pubkey type is not allowed for validators | 0 | 0 | 1 |
| panic:insufficient balance | 1 | 0 | 1 |
| panic:member not found | 0 | 1 | 1 |
| panic:nothing to withdraw | 1 | 0 | 1 |
| panic:pad: Transfer # more WUGNOT to pad then Buy (free=# prepaid=# have=# reserved=#  | 1 | 0 | 1 |
| panic:pool is closed | 1 | 0 | 1 |
| panic:send at least #ugnot, got #ugnot | 0 | 0 | 1 |
| unauthorized | 1 | 0 | 1 |

### First mismatches

| Height | Tx | Mainnet | Foresight |
|---|---|---|---|
| 26202 | `3uhfVa/+1oJQ` | panic:access restricted: not moderator | panic:post with specified slug already exists |
| 26205 | `NR2p/5y9gn0H` | panic:access restricted: not moderator | panic:post with specified slug already exists |
| 73522 | `ZxoLyzMZNF0a` | vesting-locked | success |
| 87677 | `/vt7gowmFvIr` | out-of-gas | insufficient-coins |
| 92959 | `fiD6qlnZI5lv` | out-of-gas | panic:[GNOSWAP-POSITION-#] slippage failed || Price Slippage Check(amount#(#) >= amoun |
| 111963 | `o0VKWqI8M8Vu` | storage-deposit | panic:[GNOSWAP-POSITION-#] slippage failed || Price Slippage Check(amount#(#) >= amoun |
| 112675 | `j+d9lpiWl43A` | out-of-gas | panic:[GNOSWAP-GNFT-#] cannot transfer to self || cannot approve to current owner # fo |
| 112854 | `pr7uXFOtKw9m` | out-of-gas | vesting-locked |
| 113755 | `Iy7Rn1DT/3o5` | storage-deposit | panic:[GNOSWAP-POSITION-#] slippage failed || Price Slippage Check(amount#(#) >= amoun |
| 114147 | `EMt25twaQ3Up` | vesting-locked | panic:insufficient balance |
| 114204 | `02eSw/4zl+9G` | out-of-gas | panic:[GNOSWAP-STAKER-#] zero liquidity: positionId(#) has no liquidity |
| 114871 | `AdXtJVy7SSyF` | out-of-gas | success |
| 129247 | `QeUPSkb5H+gt` | vesting-locked | panic:[GNOSWAP-POSITION-#] slippage failed || Price Slippage Check(amount#(#) >= amoun |
| 131292 | `r6Ui5nOkIW2Y` | panic:[GNOSWAP-POSITION-#] slippage failed || Price Slippage Check(amount#(#) >= amoun | panic:insufficient balance |
| 136675 | `KKASlihk4xPf` | vesting-locked | panic:[GNOSWAP-POSITION-#] slippage failed || Price Slippage Check(amount#(#) >= amoun |
| 138941 | `TbTeXb2RbY/z` | out-of-gas | vesting-locked |
| 140003 | `UZUb4TaRe+CR` | vesting-locked | panic:insufficient balance |
| 140013 | `PPXIxSx6XThx` | vesting-locked | panic:insufficient balance |
| 142196 | `QF8SP/rSkbos` | vesting-locked | success |
| 143355 | `+jUO3IuTkm+w` | out-of-gas | panic:[GNOSWAP-POSITION-#] slippage failed || Price Slippage Check(amount#(#) >= amoun |

### Not predicted

Predicted 756 of 778. The rest are left out of the score above; their reasons:

| Why not predicted | Mainnet said | Count |
|---|---|---:|
| pre-execution | storage-deposit | 18 |
| pre-execution | panic:pad: Transfer # more WUGNOT to pad then Buy (free=# prepaid=# have=# reserved=#  | 2 |
| code-bearing | panic:invalid package path | 1 |
| session | unauthorized | 1 |

A skip is a limit of the fork, not a result. `signature`, `code-bearing` and `session` are state a fork at head cannot reproduce; `pre-execution` means the node rejected the transaction before running it, usually a balance or account that has moved since its height.
