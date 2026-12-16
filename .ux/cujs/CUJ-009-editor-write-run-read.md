---
id: CUJ-009
schema: 1
title: Write a model against an SPSS file, run it and read the output in the Ninety editor
actor: "PhD student who keeps her data in bpnf_wave1.sav (412 rows, 18 variables, -999 declared missing in SPSS, one text column, one name longer than 8 characters) and has used the Mplus Editor before"
goal: "Get correct Mplus output for a three-factor CFA without exporting data, typing NAMES, USEVARIABLES or MISSING, or counting characters"
criticality: critical
entry_point: "Double-click bpnf_cfa.inp in File Explorer (Ninety is the app for .inp files), or open Ninety and press Ctrl+O"
preconditions:
  - "Ninety and Mplus 9 are installed; Ninety found Mplus.exe on its own"
  - "bpnf_cfa.inp holds only TITLE, DATA: FILE = bpnf_wave1.sav;, ANALYSIS, MODEL and OUTPUT"
steps:
  - n: 1
    action: "Open bpnf_cfa.inp"
    expect: "The input opens in the editor; the variables panel lists the 18 variables of bpnf_wave1.sav with their SPSS labels; school is shown as left out (text); teacher_support is listed as tchsupp"
  - n: 2
    action: "Type a new line in MODEL: 'autfrus-relfrus ON s' and pick sex from the suggestions"
    expect: "Suggestions show variable names with their labels as she types; the text column is not offered; a line past column 90 is accepted without any message"
  - n: 3
    action: "Press F5 (Run)"
    expect: "The input is saved, Run shows that Mplus is running, and within seconds the output opens next to the input at MODEL FIT INFORMATION"
  - n: 4
    action: "Open the Full input tab"
    expect: "It shows the input Mplus ran: NAMES from the file, USEVARIABLES from the model (with sex), MISSING = ALL (-999), lines wrapped under 90 characters"
  - n: 5
    action: "Press Export and choose 'Variables in the model'"
    expect: "A folder appears next to the input with the full .inp, an Mplus .dat with only the used variables, and a codebook; the full input runs in the plain Mplus Editor"
success_criteria:
  - "Number of observations in the output equals 412"
  - "bpnf_wave1.sav is never changed; converted data lives in the .ninety folder and is rebuilt only when the .sav changes"
  - "No dialog appears during the whole journey"
---

## Narrative

The everyday loop in the new editor: open an input that points at the data file the researcher already has, write only the model, run, read. Everything Mplus needs besides the model is built on each run.

## Out of scope

Helper buttons that write syntax (two-level, estimator), output features beyond navigation, and the fit reporting standard.
