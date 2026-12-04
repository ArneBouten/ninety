---
id: CUJ-003
schema: 1
title: See mistakes before Mplus runs
actor: "Master's student who mistyped a variable name and forgot a semicolon"
goal: "Learn what is wrong in plain words and decide not to run"
criticality: high
entry_point: "File Explorer, typo.inp with a misspelled name in MODEL and a missing semicolon"
preconditions:
  - "Ninety and Mplus are installed"
steps:
  - n: 1
    action: "Right-click typo.inp and choose Ninety, then Tidy and run in Mplus"
    expect: "A 'Ninety' dialog lists 'Line 7: anxety is not in NAMES. Did you mean anxiety?' and asks 'Run anyway?'"
  - n: 2
    action: "Choose Cancel"
    expect: "The dialog closes and Mplus does not start"
success_criteria:
  - "No typo.out is written"
---

## Narrative

Ninety catches a typo and a missing semicolon and lets the user stop before Mplus produces a confusing error.

## Out of scope

Fixing the mistakes for the user.
