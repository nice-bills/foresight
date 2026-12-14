# Launch post (draft, not posted)

For the day the submission goes in. One post, with the film. Fill the TODOs; delete any line that is not true that day.

```
Foresight is live for the Gnome Tavern hackathon.

It shows what a Gno GovDAO proposal changes before anyone votes: red flags, page diffs, balance and validator changes. Run on a local copy of mainnet.

Code + 87 s film: https://github.com/nice-bills/foresight
TODO: YouTube link
```

Length: 279 characters (under the 280 limit; links count as 23).

Notes:
- Say "live" only if the realm loads. If it does not, change the first line to "Foresight is submitted to the Gnome Tavern hackathon."
- No Gno.land logo or official-looking image. Use the film's thumbnail (`video/out/thumbnail.png`).
- Do not add mainnet or testnet links until they load.

## Longer version (for a forum or Discord post)

```
I built Foresight for the Gnome Tavern hackathon. It is a command-line tool that runs a GovDAO proposal on a local copy of gno.land mainnet and prints a one-page "fiscal note": the outcome, HIGH and MED red flags, realm page diffs, balance changes, and permission, member and validator changes. Nothing is sent to mainnet.

How close is the copy? I replayed all 351,124 mainnet transactions and graded each against mainnet: 97.69% same outcome, 95.74% gas within 1%. Smart-contract calls match 93.89%. It is close, not exact. A suite of 56 end-to-end checks passes, including 14 disguised attack proposals that each raise a HIGH flag.

What does not work well: guessing which transactions will fail (8.07% precision against a 0.22% base rate across all of mainnet; 61.18% against 56.00% for always saying "fail" on a failure-heavy test set). There is no web UI and no outside user yet. If you vote on GovDAO proposals, I would like to hear what you would want in a note: https://github.com/nice-bills/foresight
```

Length: 1010 characters.
