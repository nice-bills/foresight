# Example transactions

Three real mainnet transactions, taken from `data/tx-exports/mainnet.gno.land`
and stored unsigned (signatures dropped) so `foresight preview -tx` can sign
them with the fork's local key.

| File | From the export | What it does |
|---|---|---|
| `reaper-post.json` | `backup_0224841-0229682.jsonl` | `MsgCall` to `gno.land/r/moul/x/reaper/v0.Post("Hello World!", 10)`, 1 GNOT fee |
| `wugnot-deposit.json` | `backup_0000001-0100000.jsonl` | `MsgCall` to `gno.land/r/gnoland/wugnot.Deposit`, sending 1 GNOT, 8209 ugnot fee |
| `send.json` | `backup_0000001-0100000.jsonl` | `MsgSend`, 1 GNOT from one account to another, 1361 ugnot fee |

Each file keeps the original `caller` / `from_address`, its `fee`, and its
`memo`; `signatures` is `null`. At preview time Foresight replaces the sender
with the ordinary local stand-in key `fsuser` (`scripts/standin_key.sh`) and
signs again, so the note's balance rows are what that account would lose or
gain. `fsuser` is not a GovDAO member and not a run submitter, and the note says
so, labels it `stand-in key fsuser`, and names its fork balance. The original
address stays in the file and in the note's provenance. Details:
`docs/tx-preview.md`.

These are examples, not regressions: run them on a live fork with

```
foresight preview -tx testdata/txs/reaper-post.json
foresight preview -tx testdata/txs/wugnot-deposit.json
foresight preview -tx testdata/txs/send.json
foresight preview -msg-call gno.land/r/moul/x/reaper/v0,Post,hello,0
```

`reaper.Post` and `wugnot.Deposit` are permissionless, so both should succeed
from a fresh key. The send has no realm page to diff; its note should show two
balance rows and no pages.
