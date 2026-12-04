---
id: CUJ-004
schema: 1
title: Undo the last tidy
actor: "Researcher who wants their own layout back after Ninety rewrapped a long title"
goal: "Restore the file exactly as it was before Ninety changed it"
criticality: high
entry_point: "File Explorer, model.inp that Ninety tidied a moment ago"
preconditions:
  - "Ninety tidied model.inp once"
steps:
  - n: 1
    action: "Right-click model.inp and choose Ninety, then Undo last tidy"
    expect: "A dialog says 'model.inp is back to how it was before the last tidy.'"
  - n: 2
    action: "Choose Undo last tidy again"
    expect: "A dialog says 'Ninety has no earlier version of model.inp.'"
success_criteria:
  - "model.inp is byte for byte the file from before the tidy"
---

## Narrative

Every change can be taken back, so trying Ninety carries no risk.

## Out of scope

Undo of more than the last 20 tidies of one file.
