# Rules

A deterministic table that computes a suggestion and three options for each case (`internal/app/rules`).
**The model only observes and writes explanations; the numbers and suggestion on this page are computed by code, not the LLM.**
Each table row has a test in `internal/app/rules/rules_test.go`.

## Inputs

| Name | Source | Value |
| ---- | ------ | ----- |
| `reason` | return detail from the marketplace | `ITEM_DAMAGED`, `MISSING_ITEM`, `NONRECEIPT`, `DIFFERENT_COLOR`, `WRONG_SIZE`, `WRONG_ITEM`, or another code |
| `buyer` | model finding, `buyer` side | strongest strength: `none`, `low`, `medium`, `high` (from finding `clarity`) |
| `seller` | model finding, `seller` side | strongest strength: `none`, `low`, `medium`, `high` |
| `qty` | return detail | item quantity (1 when absent) |
| `price` | return detail | item price in rupiah |
| `confidence` | model, 0–1 | recorded for traceability, **not used** to compute the decision |
| buyer video | video observation | visible item/condition, the start of the package video, and the label number when fully readable |

Before the table: empty findings → the check **fails** (`check_failed`), there is no suggestion, and no numbers are invented. The model confidence number is never the basis for a Go decision.

## Table (the first matching row wins)

| # | Condition | Suggestion | Suggestion confidence |
| - | ------- | ----- | --------------- |
| R1 | `reason = ITEM_DAMAGED` and `buyer ≥ high` | **Accept** — damage likely occurred in transit / is a manufacturing defect | `high` when `seller ≥ high`, otherwise `low` |
| R2 | `reason = MISSING_ITEM` and `seller ≥ high` (packing video shows the complete item) | **Dispute** with an evidence package; checked before R14, so an undamaged item in the buyer video never weakens it | `high`; `medium` when the buyer evidence is also strong |
| R3 | `reason = WRONG_SIZE` and `seller ≥ high` (size matches the order) | **Accept** | `high` |
| R4 | `reason = WRONG_SIZE` | **Accept** — wrong size is the buyer's choice, not a defect | `low` |
| R5 | `reason = NONRECEIPT` and `seller ≥ high` (courier handover evidence) | **Dispute** with tracking evidence | `high` |
| R6 | `reason = NONRECEIPT` | **Partial refund 30%** — a dispute is weak without handover evidence | `low` |
| R7 | `reason = DIFFERENT_COLOR` and `seller ≥ high` (catalog photo/lighting) | **Partial refund 30%** — color is difficult for both sides to prove | `medium` |
| R8 | `reason = DIFFERENT_COLOR` | **Partial refund 30%** | `low` |
| R9 | `buyer ≥ high` and `seller ≥ high` contradict each other | **Partial refund 30%** — both sides' evidence is ambiguous | `medium` |
| R10 | `reason = MISSING_ITEM` and `qty > 1` | **Partial refund for one unit** (`price / qty`) | `low` |
| R11 | `reason = MISSING_ITEM` | **Partial refund 30%** | `low` |
| R12 | `buyer ≥ high` (strong buyer evidence, no counter-evidence) | **Accept** | `low` |
| R13 | all other cases (no strong evidence from either side) | **Partial refund 30%** | `low` |
| R14 | `reason = MISSING_ITEM`, buyer unboxing video shows the item claimed to be missing (stored analyses only: the checklist answer "no damage" does not count as seeing the item) | **Dispute** candidate; remains yellow until the seller checks the frame and decides | `low` |
| R15 | `reason = ITEM_DAMAGED`, buyer unboxing video shows the item is damaged, and there is no packing video | **Accept** (or partial refund when another reason/rule is more specific) | `low` |
| R16 | `reason = ITEM_DAMAGED`, `seller ≥ high`, and no strong buyer evidence (checked after R1) | **Dispute** — the item was intact when shipped, or the opening tool caused the damage | `medium` |
| R17 | `reason = WRONG_ITEM` and `seller ≥ high` with a packing video (checked before R9) | **Dispute** with the packing video | `medium` |
| R18 | After any row: repeated answers about the packing video contradicted each other (one proves the seller right, one proves them wrong), or only one answer was left. An unsure answer is simply outvoted (`votes_split`, set by the server, never by the model) | Option unchanged (the majority decides it) | `dispute` becomes `low` (no suggestion); any other `high` becomes `medium` |

### Video observation rules

- The unboxing video is always buyer evidence and the packing video is always seller evidence; the server determines ownership from the upload type, not the model.
- `observe_video` answers a fixed checklist for each opened video as `video.checklist` items with only `{id, jawaban, detik}`. Every answer is `ya`, `tidak`, or `tidak terlihat`; `detik` is a number or `null`, and code validates it against the measured video duration.
- For cases with videos the model answers the checklist three times (`GEMINI_VIDEO_VOTES`) and the majority decides what each video proves. Answers about one video are taken from one ballot, never mixed, so weak ballots cannot add up to strong evidence; without a majority every answer becomes `tidak terlihat`. This reduces, but does not remove, variation between checks.
- Free-form evidence sentences stay in the separate `findings` field, as in prompt-v10. Code validates each checklist item independently, so a partial checklist never discards valid free-form findings; rules count those findings normally.
- Code maps checklist answers to sides: packing that shows the item intact through an uncut recording and sealed at the end supports **seller**; packing that shows damage or shortage before shipment supports **buyer**; an unseen condition stays **neutral**.
- In unboxing, a cutting tool touching the contents with damage aligned to its path supports **seller**; a package still sealed at the start with damage visible and no tool touching the contents supports **buyer**; a package already open at the start is **neutral**, because the moment of damage is not recorded. All `tidak terlihat` answers remain neutral and do not create a claim.
- Every buyer video that was opened must have its own source-labelled finding; the prompt gives separate checklist ids when there is more than one buyer video. If both the checklist and free-form findings are empty or invalid, the model gets one follow-up and the second failure produces neutral findings only.
- R14 uses only the buyer video observation: a complete visible item makes it a **dispute** candidate with `low` confidence (yellow), not an automatic decision.
- R15 uses a buyer video that shows damage **and** the absence of a packing video; the result is `accept` with `low` confidence.
- Compare the label number only when it is fully visible. A complete number that differs from the order number is a neutral finding for frame review; a partially visible/unreadable number is also neutral and is not compared as a mismatch.
- `low` confidence means a yellow result that **needs your decision** — including every case without seller evidence (a packing video). The case detail links to `#/unggah?order={order_sn}` so the seller can add packing evidence for a later recheck.

## Calculations (always by code)

| Option | Loss | Description |
| ------- | ---- | ---------- |
| Accept | `price` | returned item value and return shipping cost are unknown, so both are calculated as 0 |
| Partial refund | offered amount | R10: `price / qty`; otherwise 30% of `price` |
| Dispute | `0` (if won) | the option note lists `price` as the loss if the dispute is rejected |

All three options are always displayed with their losses; the suggested option is marked `recommended`.
The rules never force one option: the seller decides at approval gate G1.
