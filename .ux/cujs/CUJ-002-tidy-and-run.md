---
id: CUJ-002
schema: 1
title: Tidy and run an input with long lines
actor: "Researcher with an 84-item questionnaire whose NAMES line and file path run past 90 characters"
goal: "Run the model in Mplus without counting characters or typing USEVARIABLES"
criticality: critical
entry_point: "File Explorer, folder with model.inp and its data file"
preconditions:
  - "Ninety and Mplus are installed"
  - "model.inp has lines over 90 characters, no USEVARIABLES, and a MODEL that uses a subset of NAMES"
steps:
  - n: 1
    action: "Right-click model.inp and choose Ninety, then Tidy and run in Mplus"
    expect: "No dialog appears; an Mplus console window opens and closes"
  - n: 2
    action: "Wait for Mplus to finish"
    expect: "model.out opens in the Mplus editor and shows no 'Input line exceeded 90 characters' warning"
success_criteria:
  - "model.inp has no line over 90 characters and holds a USEVARIABLES line under the Ninety marker"
  - "The output's 'Number of observations' equals the number of rows in the data file"
---

## Narrative

The everyday path: an input with long lines goes to Mplus clean, and the output opens.

## Out of scope

Mixture models, where Ninety leaves USEVARIABLES alone.
