# Foresight: reaper Post via -msg-call

**Result: succeeds** (gas 3365592, simulated at height 1910651)

**Signed on the fork as a stand-in.** stand-in key fsuser `g12jd23jjpy27cwn6yqcz0ts24xp7cc0fxz3pqfj` is an ordinary local test account, not the transaction's sender: it has no GovDAO membership and no run-submitter right, and it is funded with 100 GNOT on this fork. The fork is slim (only governance history is replayed), so membership-, permission- and balance-gated steps can behave differently from mainnet. Its balance change below is what the sender's account would see only if it started from that balance with the same permissions.

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Fiscal note

- Pages changed: 1
- Balances changed: 1
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/r/moul/x/reaper/v0

| Address | Denom | Before | After | Change |
|---|---|---|---|---|
| stand-in key fsuser `g12jd23jjpy27cwn6yqcz0ts24xp7cc0fxz3pqfj` | ugnot | 100000000 | 99794600 | -205400 |

### gno.land/r/moul/x/reaper/v0: (changed, +7 −2)

```diff
  ## On the table right now
  
- Nothing has expired. Every note here is still paid for.
+ - **1 expired notes**, about 9 bytes of state
+ - refunds roughly **0.0009 GNOT** to the reaper
+ - against **0.005 GNOT** of gas at the floor price, break-even at 50 bytes
+ - verdict: **not worth the gas yet**
  
+ [Reap them](/r/moul/x/reaper/v0$help&func=Reap&limit=100)
+ 
  ## Board
  
- Empty. [Post the first note](/r/moul/x/reaper/v0$help&func=Post&body=hello&ttl=0)
+ - `#0` hello | 5 bytes by g12jd23jjpy27cwn6yqcz0ts24xp7cc0fxz3pqfj, **reapable**
  
  ---
```


_Report digest: `aca18efb1ccd5815b6c138baa24e749d878af03f2e7186ff52441b1d01100305`_
