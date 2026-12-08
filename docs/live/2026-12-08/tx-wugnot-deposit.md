# Foresight: wugnot-deposit.json

**Result: succeeds** (gas 7049083, simulated at height 1910651)

**Signed on the fork as a stand-in.** stand-in key fsuser `g12jd23jjpy27cwn6yqcz0ts24xp7cc0fxz3pqfj` is an ordinary local test account, not the transaction's sender: it has no GovDAO membership and no run-submitter right, and it is funded with 100 GNOT on this fork. The fork is slim (only governance history is replayed), so membership-, permission- and balance-gated steps can behave differently from mainnet. Its balance change below is what the sender's account would see only if it started from that balance with the same permissions.

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Fiscal note

- Pages changed: 1
- Balances changed: 2
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/p/nt/grc20/v0, gno.land/r/gnoland/wugnot

| Address | Denom | Before | After | Change |
|---|---|---|---|---|
| stand-in key fsuser `g12jd23jjpy27cwn6yqcz0ts24xp7cc0fxz3pqfj` | ugnot | 100000000 | 98887491 | -1112509 |
| g15vj5q08amlvyd0nx6zjgcvwq2d0gt9fcchrvum | ugnot | 0 | 1000000 | +1000000 |

### gno.land/r/gnoland/wugnot: (changed, +2 −2)

```diff
  
  * **Decimals**: 0
- * **Total supply**: 0
- * **Known accounts**: 0
+ * **Total supply**: 1000000
+ * **Known accounts**: 1
```


_Report digest: `bebe42394ec86652c1bd3313415f47f1adb6c42365ff204100adf29aee89a63b`_
