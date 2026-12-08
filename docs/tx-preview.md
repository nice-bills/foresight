# Any-transaction preview (-tx / -msg-call): the stand-in account

`foresight preview -tx tx.json` and `-msg-call pkg,func,args` cannot hold the
original sender's key. They sign on the fork as one ordinary local key and say
so in the note. This page explains why that key is `fsuser` and not `fs1`, and
what the note claims.

## The key

- **Name:** `fsuser`, in `data/local/keys` (created by
  `scripts/standin_key.sh`; throw-away, no funds on any real chain).
- **Balances:** funded only by the fork's genesis, at 100 GNOT
  (`100000000ugnot`) — enough for an ordinary call, a 1 GNOT send, and fees.
- **Not a GovDAO member.** `scripts/gen_member_swap.py` swaps T1 membership to
  `fs1..fs3` only.
- **Not a run submitter.** `scripts/fork.sh` keeps mainnet's `run_submitters`
  and adds `fs1..fs3`; `fsuser` is not added.

`fs1` is wrong for `-tx`: it is a swapped-in T1 member with 1M GNOT, so a
membership-, permission- or balance-gated transaction would succeed on the fork
where the real sender fails on mainnet. `fsuser` fails those steps the way a
stranger would, which is the honest preview.

## Funding it in genesis

The key must exist in the genesis balances. `scripts/standin_key.sh` creates the
key if missing and prints the `gentrim -extra-balances` line:

```
scripts/standin_key.sh -home data/local/keys                 # print addr=100000000ugnot
scripts/standin_key.sh -out .cache/fork/standin_bal.txt      # also write it to a file
```

`scripts/fork.sh` needs **one line** added immediately after its
`printf '%s=1000000000000ugnot\n' "$K1" "$K2" "$K3" > "$F/extra_bal.txt"` line:

```bash
scripts/standin_key.sh -home "$KEYHOME" >> "$F/extra_bal.txt"   # fund the ordinary -tx stand-in key
```

Rebuild the base (`scripts/fork.sh --refresh`) for it to take effect. Until then
`fsuser` exists but is unfunded, and every `-tx` note says
"which is not funded on this fork" — true, not hidden.

## What the note claims

The balance table labels the key **`stand-in key fsuser`** (not "you"), and the
paragraph above the fiscal note says:

- it is an ordinary local test account, not the transaction's sender;
- it has no GovDAO membership and no run-submitter right;
- whether it is funded on the fork, and with how much;
- the fork is slim (only governance history is replayed), so membership-,
  permission- and balance-gated steps can differ from mainnet;
- its balance change is what the sender would see **only if** it started from
  that balance with the same permissions.

## What the run watches

`-tx` / `-msg-call` snapshot the same scope a proposal preview does: the touch
plan (`internal/touch`), the consensus validator set (`chain:validators`), the
member store's public page, and the page of any proposal the transaction
executes. After an `ExecuteProposal` call the note reads the proposal status, so
"the transaction succeeded while GovDAO did nothing" is reported as a failure
with the reason, not a clean no-op. The run waits for the block after the
transaction before the "after" snapshot (end-of-block validator updates), and
`-warm` / `-fast-blocks` work exactly as they do for `-proposal`.

## One cold node at a time

Every cold preview — `foresight preview` (proposal or tx), `foresight watch`,
`scripts/preview.sh`, `scripts/predict-run.sh` — holds the flock on
`.cache/fork/run.lock` for the whole run. `fork.Node.Start` also refuses a port
that already answers and verifies its own node (`/status` moniker, active unit,
main process on this data dir).
