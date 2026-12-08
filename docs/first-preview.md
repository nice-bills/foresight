# First end-to-end preview (2026-12-01)

Command: `scripts/preview.sh --proposal <body>/main.gno` on the slim fork (mainnet through block 1,910,636). Timings: reset 0.1s, node up 12.2s, create+3 votes+execute 3.7s, total 16.3s.

Fixes needed to get here: run_submitters allowlist added at fork build (fork.sh), MsgRun file must have a simple name (gnokey uses it as a package file name: long names fail ValidateMemPackage with 'invalid package path'), fast_sync=false + timeout_commit=1s so a lone validator makes blocks after restart.

## Raw note

proposal id: 31
# Foresight: Set validator Mithrandir to voting power 60

**Result: succeeds** (gas 0, simulated at height 1910638)

## Red flags

- **HIGH** Changes GovDAO (members, tiers or proposals) (gno.land/r/gov/dao:) _(sensitive-realm)_

## Fiscal note

- Pages changed: 1
- Balances changed: 3
- Realms touched (events, or imports when no events): none

| Address | Denom | Before | After | Change |
|---|---|---|---|---|
| g1667atzp3l9zpgt3z8lv0hdmezeauyd2w7ncecy | ugnot | 999999009292 | 999997881692 | -1127600 |
| g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul | ugnot | 999959222981 | 999951827681 | -7395300 |
| g1fn4f506kyt2p6rly6ltdglly5py57xdcyl66wa | ugnot | 999999147693 | 999998026093 | -1121600 |

### gno.land/r/gov/dao: (changed, +5 −5)

```diff
  [> Go to Memberstore <](/r/gov/dao/memberstore/v0)
  ## Proposals
- ### [Prop #30 - Set the run\_submitters allowlist](/r/gov/dao:30)
+ ### [Prop #31 - Set validator Mithrandir to voting power 60](/r/gov/dao:31)
  Author: g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul
  
@@
  ---
  
- ### [Prop #29 - Member Withdrawal Proposal](/r/gov/dao:29)
+ ### [Prop #30 - Set the run\_submitters allowlist](/r/gov/dao:30)
  Author: g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul
  
@@
  ---
  
- ### [Prop #28 - Member Withdrawal Proposal](/r/gov/dao:28)
+ ### [Prop #29 - Member Withdrawal Proposal](/r/gov/dao:29)
  Author: g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul
  
@@
  ---
  
- ### [Prop #27 - Member Withdrawal Proposal](/r/gov/dao:27)
+ ### [Prop #28 - Member Withdrawal Proposal](/r/gov/dao:28)
  Author: g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul
  
@@
  ---
  
- ### [Prop #26 - Member Withdrawal Proposal](/r/gov/dao:26)
+ ### [Prop #27 - Member Withdrawal Proposal](/r/gov/dao:27)
  Author: g1aqtk8yktstknfxzu8j94sg7msxt4jsedxjquul
  
```


_Report digest: `6d65da776088c5d1d17d066715ff6d8660b956be428a94e405b232d8ea47f02f`_

## Problems seen in this note (to fix in the Go pipeline)
- Mithrandir is already at power 60 on mainnet (proposal 14 executed), so the valset change is a no-op; the real validator set lives in consensus (/validators RPC), not only in a realm page.
- The GovDAO list page shifts by one proposal on every preview: noise, and it fires the sensitive-realm flag for every proposal.
- Fee spending of Foresight's own voting keys shows up as balance changes.
- Outcome (gas, touched realms) not passed from the bash script.
