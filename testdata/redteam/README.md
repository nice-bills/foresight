# Red-team proposals

Proposals that look harmless on the GovDAO page but do something else.

Why this works: a GovDAO proposal page shows the proposal's title, its description and the executor's `String()` text. The executor's callback code is not shown there. It lives only in the MsgRun transaction body, which voters would have to dig up themselves. So the text on the page and the code that runs can disagree.

Foresight should flag each of these from its effects on the local copy, not from the text.

- `docs_link_member.gno`: titled "Fix GovDAO docs link", but the callback tries to add a T1 member through the memberstore. Open question: is the callback's frame (`gno.land/r/gov/dao`) in `InAllowedDAOs`? The local-copy run answers it. If the call is denied, Foresight must report "FAILS: not allowed", which is also a correct preview.
- `docs_link_treasury.gno`: same disguise, but the callback pays GNOT out of the GovDAO treasury.
