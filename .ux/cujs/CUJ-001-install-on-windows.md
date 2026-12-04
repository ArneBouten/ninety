---
id: CUJ-001
schema: 1
title: Install Ninety on Windows
actor: "PhD student who runs Mplus on a university Windows laptop without administrator rights and has never installed a helper tool"
goal: "Get Ninety into the right-click menu of .inp files without admin rights or extra software"
criticality: critical
entry_point: "Downloaded Ninety-Setup-Windows-x64.exe in the Downloads folder"
preconditions:
  - "Windows 10 or 11, signed in as a standard user"
  - "Ninety is not installed"
steps:
  - n: 1
    action: "Double-click Ninety-Setup-Windows-x64.exe and confirm any Windows warning"
    expect: "A dialog titled 'Ninety' says 'Ninety is installed.' and tells where to find the menu"
  - n: 2
    action: "Right-click any .inp file in File Explorer (on Windows 11, then Show more options)"
    expect: "The menu shows 'Ninety' with 'Tidy and run in Mplus', 'Tidy' and 'Undo last tidy'"
success_criteria:
  - "'Ninety for Mplus' is listed in Settings, Apps, Installed apps"
  - "The menu entries are still there after signing out and in again"
---

## Narrative

A student finds Ninety on the website and wants the right-click menu without asking IT for help.

## Out of scope

Mac install (CUJ-006); signed installers.
