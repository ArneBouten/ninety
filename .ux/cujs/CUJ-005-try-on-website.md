---
id: CUJ-005
schema: 1
title: Try Ninety on the website
actor: "Mplus user who found the page through a colleague and wants to see what Ninety does before installing anything"
goal: "See their own input tidied and checked in the browser"
criticality: medium
entry_point: "The Ninety website"
preconditions:
  - "A browser with JavaScript; no account"
steps:
  - n: 1
    action: "Switch the sample sheet between Before and After Ninety"
    expect: "Before shows text past the amber column-90 line struck through; After shows no line past it and lists the changes"
  - n: 2
    action: "Paste an input into 'Your input' and choose Tidy"
    expect: "The result shows the tidied input with line numbers and a list of changes and problems"
success_criteria:
  - "Copy result puts the tidied input on the clipboard or explains why it can't"
---

## Narrative

A visitor sees the effect on their own input before downloading anything.

## Out of scope

The data-file checks, which need the file on the computer.
