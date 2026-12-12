# Gnome Tavern: what could get us rejected

Source: the hackathon page sections "What Your Submission Needs", "Eligibility and Rules" and "Update: Mainnet Deployment Required" (read 2026-12-12).

| Requirement | State | Action |
|---|---|---|
| Live on testnet, with the link given, and working **when we submit** | Deployed (heights 1813708 and 1813710, both succeeded) but not enabled, because GPAS has been stalled since 05:11Z | Submit only after GPAS shows "passed"; the watcher is running |
| Live on mainnet with the same key, and the two lines at the top of Details | Not yet. The mainnet wallet is empty, and mainnet uses the inert policy too | Wait for the GNOT batch (due by Dec 16 13:00Z), ask the owner, deploy, then edit Details before Dec 18 01:00Z |
| Genuine Gno component | notes realm and pagediff package | The realm must show real notes on gnoweb, not an empty page (publish helper) |
| Works as described in the deployment | The realm stays empty until notes are posted | Post 2-3 real notes once enabled; the README says exactly what the realm does |
| Public repo | github.com/nice-bills/foresight | Run e2e, then push the final state |
| README explains what it does and how to use it | The current README is a status log and says "no UI yet" | Rewrite it: pitch, gnoweb link, quick start, screenshots, honest numbers |
| Demo video showing it working | Being animated | The owner uploads it as unlisted to YouTube |
| Short description | Drafted in docs/submission-draft.md | - |
| No "Gno" prefix and no official-looking branding | The name is "Foresight" | Keep "gno.land" out of the name and the logo |
| Not slides, mockups or mass-generated work | Real CLI, real runs, real tests | The video must show real output (it does) |

Deploy key: `~/.config/foresight-deploy/`, outside the repo and readable only by the owner.
- Contents: the gnokey home `keys/` (key name `foresight`), `password`, and `mnemonic-and-address.txt`.
- Address: g15fy6ukj6ywd5vgam05gcq94w7jw8az3lujsvvh.
- The mainnet deploy must use this key.
