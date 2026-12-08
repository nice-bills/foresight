# Foresight: reaper-post.json

**Result: succeeds** (gas 3365821, simulated at height 1910651)

**Signed on the fork as a stand-in.** stand-in key fsuser `g12jd23jjpy27cwn6yqcz0ts24xp7cc0fxz3pqfj` is an ordinary local test account, not the transaction's sender: it has no GovDAO membership and no run-submitter right, and it is funded with 100 GNOT on this fork. The fork is slim (only governance history is replayed), so membership-, permission- and balance-gated steps can behave differently from mainnet. Its balance change below is what the sender's account would see only if it started from that balance with the same permissions.

**Fork copy.** Member tiers, YES percentages and validator powers are the copy's, not mainnet's.

## Fiscal note

- Pages changed: 1
- Balances changed: 1
- New packages: 0
- Realms touched (those that emitted events, else the ones the tx calls or imports): gno.land/r/moul/x/reaper/v0

| Address | Denom | Before | After | Change |
|---|---|---|---|---|
| stand-in key fsuser `g12jd23jjpy27cwn6yqcz0ts24xp7cc0fxz3pqfj` | ugnot | 100000000 | 98813900 | -1186100 |

### gno.land/r/moul/x/reaper/v0: (changed, +1 −1)

```diff
  ## Board
  
- Empty. [Post the first note](/r/moul/x/reaper/v0$help&func=Post&body=hello&ttl=0)
+ - `#0` Hello World! | 12 bytes by g12jd23jjpy27cwn6yqcz0ts24xp7cc0fxz3pqfj, expires at 1910662
  
  ---
```


_Report digest: `c3e3f734d9f9bf8039738648cf678b3bb7eefc520e5847f65d6162b4850f8b61`_
