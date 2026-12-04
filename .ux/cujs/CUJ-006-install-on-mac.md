---
id: CUJ-006
schema: 1
title: Install Ninety on a Mac and tidy from Finder
actor: "Researcher on a MacBook who runs Mplus for Mac and has never opened Terminal"
goal: "Use Ninety from Finder's right-click menu"
criticality: high
entry_point: "Downloaded Ninety-macOS.zip in Downloads"
preconditions:
  - "macOS 13 or later, Mplus for Mac in /Applications/Mplus"
steps:
  - n: 1
    action: "Unzip, open Ninety, and allow it in System Settings, Privacy and Security"
    expect: "A dialog says 'Ninety is installed.'"
  - n: 2
    action: "Right-click an .inp file in Finder and open Quick Actions"
    expect: "The submenu shows 'Tidy and run in Mplus', 'Tidy for Mplus' and 'Undo last Ninety tidy'"
success_criteria:
  - "Choosing Tidy and run in Mplus opens the .out file"
---

## Narrative

The same menu on a Mac, through Finder's Quick Actions.

## Out of scope

Notarized installer; Terminal install.
