## Backtest against mainnet

- Transactions: 594 (0 not predicted)
- Judged: 594
- **Exactly right (outcome and error kind): 235 / 594 (39.6%)**
- Right about pass/fail: 235 / 594 (39.6%)

### Will-fail confusion matrix

| | mainnet failed | mainnet passed |
|---|---:|---:|
| **Foresight said fail** | 0 | 359 |
| **Foresight said pass** | 0 | 235 |

- Precision (fail calls that really failed): 0 / 359 (0.00%)
- Always-say-fail baseline on this corpus: 0 / 594 (0.00%) — compare the precision above with it
- Recall (failures caught): 0 / 0 (n/a)
- False-alarm rate (successes called failures): 359 / 594 (60.4%)

### Per class

`Right` = same outcome and class among judged predictions. `Artifact` = right outcome but a fork artifact, excluded from `Right`.

| What mainnet said | Right | Artifact | Total |
|---|---:|---:|---:|
| success | 235 | 0 | 594 |

### First mismatches

| Height | Tx | Mainnet | Foresight |
|---|---|---|---|
| 30841 | `tt2vNJP/g7D5` | success | insufficient-coins |
| 37858 | `lmMoJz0m94Zz` | success | panic:proposal closed. Accepted: true |
| 41658 | `mAaWkeLN4Ij9` | success | insufficient-coins |
| 42525 | `N4gJnvw5b+Gc` | success | insufficient-coins |
| 45025 | `70sXlcaoUF4i` | success | insufficient-coins |
| 45075 | `lQrhSlX1gh9R` | success | vesting-locked |
| 45304 | `YslWWJg/MKOu` | success | insufficient-coins |
| 46994 | `Y4F2SZSkpxjr` | success | insufficient-coins |
| 49703 | `QWXkeZdRy8CT` | success | vesting-locked |
| 56198 | `pTCPOAztzMOA` | success | insufficient-coins |
| 58246 | `DZzhPG0Ot+fv` | success | vesting-locked |
| 58353 | `XjFSLeN9pOQ/` | success | vesting-locked |
| 80563 | `ludkK3tH2lQh` | success | out-of-gas |
| 81416 | `DdFMNW00TE4E` | success | out-of-gas |
| 81420 | `1A/bYjfilNtA` | success | panic:insufficient balance |
| 85227 | `GMU7W7ceWjKI` | success | panic:[GNOSWAP-ROUTER-#] transaction expired || transaction too old, now(#) > deadline |
| 85424 | `88S2MovilX16` | success | panic:Insufficient balance: # available, # needed. |
| 85820 | `4paMIa7sL1vU` | success | panic:[GNOSWAP-ROUTER-#] transaction expired || transaction too old, now(#) > deadline |
| 85877 | `SeRS9AAYPju6` | success | panic:[GNOSWAP-ROUTER-#] transaction expired || transaction too old, now(#) > deadline |
| 85946 | `+BwkQ3QkHzuB` | success | panic:[GNOSWAP-ROUTER-#] transaction expired || transaction too old, now(#) > deadline |

### Not predicted

Every transaction was predicted.
