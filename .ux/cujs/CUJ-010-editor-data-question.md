---
id: CUJ-010
schema: 1
title: Answer the one data question before a run
actor: "Researcher whose wave2.csv was saved by Excel with semicolons and decimal commas, and who coded missing answers as -999 without declaring them anywhere"
goal: "Run the model with -999 treated as missing, without opening the CSV or writing MISSING"
criticality: critical
entry_point: "An input in the Ninety editor with DATA: FILE = wave2.csv;"
preconditions:
  - "Ninety and Mplus are installed"
steps:
  - n: 1
    action: "Press F5 (Run)"
    expect: "Mplus does not start yet; a bar above the editor says that -999 appears in 31 rows of 6 variables, with the buttons 'Missing' and 'A real value'"
  - n: 2
    action: "Choose Missing"
    expect: "The bar closes, the run starts, and the Full input shows MISSING = ALL (-999); semicolons and decimal commas were read without any question"
  - n: 3
    action: "Change one value in wave2.csv in Excel, save, and press F5 again"
    expect: "The run starts at once; the earlier answer is remembered for this data file and the data is converted again because the file changed"
success_criteria:
  - "The output's number of observations equals the CSV's rows"
  - "The answer is kept per data file, next to the input, and is visible in the Full input"
---

## Narrative

Ninety solves what it can on its own and asks only what it cannot know. An undeclared code such as -999 could be a real value, so it asks once, in place, and remembers the answer.

## Out of scope

Editing the data itself.
