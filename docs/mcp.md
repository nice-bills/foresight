# Use Foresight from an AI agent (MCP)

`foresight mcp` is a [Model Context Protocol](https://modelcontextprotocol.io) server over
stdin/stdout. Claude Code, Cursor, Codex and any other MCP client can call Foresight when
someone asks a question like *"what would GovDAO proposal 31 change?"* or *"is it safe to
call this realm function?"*.

The agent gets the same fiscal note the command line prints: the outcome, HIGH/MED red flags,
page diffs, balance changes, and validator or permission changes. Every preview runs on the
local copy of gno.land that `foresight preview` uses. **Nothing is sent to mainnet.**

## Before you start

1. Build the binary:

   ```sh
   go build -o bin/foresight ./cmd/foresight
   ```

2. The preview tools need the local fork cache and the gno binaries. If you have run
   `foresight preview` on this checkout, they are already there. If not, follow
   [rebuild-cache.md](rebuild-cache.md). The server checks for
   `.cache/fork/base`, `.cache/fork/genesis_full.json`, `bin/gnokey`, `bin/fsnode` and
   `data/local/keys`, and returns a plain error naming the missing path and this recipe
   when one is absent.

3. Start the server by hand once to check it:

   ```sh
   ./bin/foresight mcp -root "$PWD"
   ```

   It prints JSON-RPC on stdout and keeps running until stdin closes. Logs go to stderr.
   Flags: `-root` (repo root, default `.`), `-rpc` (mainnet RPC, default
   `https://rpc.gno.land`), `-indexer` (tx-indexer, default
   `https://indexer.gno.land/graphql/query`).

## Claude Code

```sh
claude mcp add foresight -- /path/to/foresight mcp
```

`claude mcp add` runs the server from the directory where you invoke Claude Code, so use the
explicit root when Foresight lives elsewhere:

```sh
claude mcp add foresight -- /path/to/foresight mcp -root /path/to/foresight
```

## Cursor

Add this to `~/.cursor/mcp.json` (your own tools) or `.cursor/mcp.json` in a project:

```json
{
  "mcpServers": {
    "foresight": {
      "command": "/path/to/foresight",
      "args": ["mcp", "-root", "/path/to/foresight"]
    }
  }
}
```

Restart Cursor, or reload the MCP servers from its settings, after saving the file.

## Codex

Add this to `~/.codex/config.toml` (or `.codex/config.toml` in a trusted project):

```toml
[mcp_servers.foresight]
command = "/path/to/foresight"
args = ["mcp", "-root", "/path/to/foresight"]
```

Restart the Codex CLI. `codex mcp list` shows the server once it is configured.

## Tools

| Tool | What it does | Needs the fork cache? |
|---|---|---|
| `preview_proposal` | Runs a GovDAO proposal on the local fork and returns its note. Give `proposal_id` for a live mainnet proposal, or `proposal_file` for a `.gno` file that creates one. | Yes |
| `preview_call` | Runs one realm call (`realm`, `function`, `args`) on the local fork and returns its note. | Yes |
| `preview_tx` | Runs a signed or unsigned transaction file (`tx_file`) on the local fork and returns its note. Supports `MsgCall`, `MsgRun` and `MsgSend`. | Yes |
| `list_recent_proposals` | Lists recent GovDAO proposals with status, read from mainnet RPC. | No |
| `read_note` | Reads a note published to the Foresight notes realm (`note_id`, optional `version`). | No |

Every preview tool takes `timeout_seconds` (default 600, minimum 10, maximum 3600). Each
preview result has two parts:

- **text content**: the Markdown fiscal note, ready to show a person.
- **structured content**: the same note as JSON, with a `digest` field. This is the shape
  `foresight preview -json` prints.

`preview_call` accepts `send`, `gas_wanted`, `gas_fee` and `signer` for the transaction it
builds. The default signer is the local stand-in key `fsuser`: not the caller's account, not
a GovDAO member, and the note says so.

### What the preview tools do with flags

The agent should explain these to a non-technical person in plain words:

- **HIGH / MED red flags** are warnings from Foresight's rules, for example "changes the
  validator set" or "halts the chain". HIGH means the note thinks it is dangerous.
- **Pages changed** are the realm pages whose rendered text would change, with a diff.
  A realm is a smart contract with a readable page.
- **Balances changed** are coin movements. A transaction preview uses a stand-in key, so a
  row for that key is not the user's own balance.
- **Fork copy** means the numbers come from a local copy of mainnet, not mainnet itself.
  GovDAO member tiers, YES percentages and validator powers are the copy's values.

## Example prompts

1. **"What would GovDAO proposal 31 change?"**

   The agent calls `preview_proposal` with `{"proposal_id": 31}`. Foresight finds the
   proposal's creation transaction through the public tx-indexer, writes its `MsgRun` body
   to a temporary `.gno` file, creates and votes on it on the local fork, executes it, and
   returns the note. If the indexer cannot find an old proposal, the agent should say so and
   ask for the creation `.gno` file, then call `preview_proposal` with
   `{"proposal_file": "path/to/proposal.gno"}`.

2. **"Is it safe to call `gno.land/r/moul/x/reaper/v0.Post` with `hello` and `0`?"**

   The agent calls `preview_call` with
   `{"realm": "gno.land/r/moul/x/reaper/v0", "function": "Post", "args": ["hello", "0"]}`.
   It gets a note with the outcome, the page diff and any flags, and can answer with the
   caveat that the call was signed by a local stand-in key, not the user.

3. **"What has GovDAO been voting on lately, and did anyone publish a note for #31?"**

   The agent calls `list_recent_proposals` (cheap, no fork) to get GovDAO ids, titles and
   statuses. If the user also has a Foresight note link, the agent calls `read_note` with that
   note id, using `rpc: "https://rpc.onyx.testnets.gno.land"` while the notes realm is only on
   testnet. It should repeat that a published note is a claim and that re-running
   `preview_proposal` is how to check it.

4. **"Preview this transaction file before I sign it."**

   The agent calls `preview_tx` with `{"tx_file": "/path/to/tx.json"}`. Foresight drops the
   file's signatures, signs as `fsuser` on the local fork, runs it and returns the note. The
   note says plainly that the stand-in account is not the original sender.

## Limits

- **One preview at a time.** A preview takes the shared heavy-run lock
  (`.cache/fork/heavy.lock`) and the cold-node lock, so it cannot collide with the end-to-end
  suite, an exact replay, or another preview. If the heavy lock is held, the tool returns at
  once with a clear message instead of waiting behind a multi-minute run.
- **Previews are slow.** About 20-30 seconds cold. The first call in a session may also wait
  for the fork copy and a node start. The default timeout is 10 minutes.
- **Live proposal lookup depends on the indexer.** `proposal_id` works when the public
  tx-indexer can return the creation transaction. The repo's watcher uses the same finder.
  For very old proposals, or when the indexer is down, use `proposal_file`.
- **The notes realm is not on mainnet yet.** `read_note` reads whatever RPC you give it. The
  realm currently lives on the Gno testnet `onyx-1`
  (`https://rpc.onyx.testnets.gno.land`); mainnet returns a "package not found" error that the
  tool explains.
- **A note is a claim.** The notes realm stores what a publisher said; it cannot re-run a
  preview. Trust comes from re-running Foresight and comparing digests.
- **The fork is close, not exact.** Read the limits in the main [README](../README.md) before
  repeating a note as fact. The replay matches mainnet's outcome on 95.14% of all
  transactions and 87.02% of smart-contract calls; after the first mismatch, state drifts.

## Troubleshooting

| Message | What to do |
|---|---|
| `the local fork cache is missing` | Build it once with `scripts/fork.sh`; see [rebuild-cache.md](rebuild-cache.md). Or start the server with `-root` pointing at the checkout that has it. |
| `another Foresight heavy run holds .cache/fork/heavy.lock` | Wait for the end-to-end suite, exact replay or other preview to finish, then ask again. |
| `the notes realm ... is not live` | Pass `rpc: "https://rpc.onyx.testnets.gno.land"` (testnet) or omit `read_note`. |
| `fetch GovDAO proposal #N from mainnet` | The indexer could not find the creation transaction. Save the proposal's creation `.gno` file and use `proposal_file`. |
| `the stand-in key fsuser has no account on this fork` | Rebuild the fork base with `scripts/fork.sh`; it funds `fsuser` through `scripts/standin_key.sh`. |
