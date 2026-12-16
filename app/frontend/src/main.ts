import './styles.css'
import { EditorState, Compartment, StateEffect, StateField, type Extension } from '@codemirror/state'
import { EditorView, keymap, lineNumbers, highlightActiveLine, highlightActiveLineGutter, drawSelection, placeholder, ViewPlugin, Decoration, WidgetType, type DecorationSet } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap, indentWithTab, toggleComment, undo, redo, selectAll } from '@codemirror/commands'
import { autocompletion, completionKeymap, closeBrackets } from '@codemirror/autocomplete'
import { search, searchKeymap, openSearchPanel, gotoLine, findNext, findPrevious } from '@codemirror/search'
import { bracketMatching, indentUnit } from '@codemirror/language'
import { api, connect, type Init, type DataInfo, type Entry, type Question, type Problem, type Layout } from './api'
import { mplus, mplusOut, completions, type VarInfo } from './mplus'
import { outline, firstStop, type Item } from './outline'
import { mplusLinter, mplusHover, assistTheme } from './assist'
import { forEachDiagnostic, nextDiagnostic } from '@codemirror/lint'
import { icon } from './icons'
import logo from './logo.png'

// ---------- state ----------

type Doc = {
  id: number
  path: string // "" for a new, unsaved input
  name: string
  state: EditorState
  saved: string
  out: string
  outPath: string
  outTime: number
  plots: boolean
  data: DataInfo | null
  dataKey: string
  section: number // line of the output heading in view
  outOnly: boolean // an output opened without its input
}

const S = {
  native: false,
  init: null as unknown as Init,
  docs: [] as Doc[],
  active: -1,
  nextId: 1,
  running: false,
  runStart: 0,
  runLog: '',
  lastRun: '',
  layout: { files: false, vars: true, output: true, filesW: 220, varsW: 290, outputPct: 46 } as Layout,
  fontSize: 13,
  folder: [] as Entry[],
  folderDir: '',
  items: [] as Item[],
  bar: null as null | { kind: 'question'; q: Question } | { kind: 'problems'; problems: Problem[] } | { kind: 'lavaan'; from: number; to: number } | { kind: 'error'; msg: string },
  varFilter: '',
  outMax: false, // output fills the window
}

const $ = <T extends HTMLElement>(sel: string) => document.querySelector(sel) as T
// Messages from Go arrive as 'RuntimeError: …'; the prefix means nothing to the user.
const errText = (e: unknown) => String((e as { message?: string })?.message ?? e).replace(/^(RuntimeError|Error):\s*/, '')
const esc = (s: string) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!)
const base = (p: string) => p.split(/[\\/]/).pop() ?? p
const dirOf = (p: string) => p.slice(0, Math.max(p.lastIndexOf('\\'), p.lastIndexOf('/')))
const cur = (): Doc | undefined => S.docs.find((d) => d.id === S.active)
const isDirty = (d: Doc) => d.state.doc.toString() !== d.saved

// ---------- shell ----------

function shell() {
  $('#app').innerHTML = `
  <div class="app">
    <header class="bar">
      <h1 class="sr">Ninety</h1>
      <img class="mark" src="${logo}" alt="Ninety">
      <button class="tile new" data-act="new" title="New (Ctrl+N)">${icon('file-plus', 'duotone')}</button>
      <button class="tile open" data-act="open" title="Open (Ctrl+O)">${icon('folder-open', 'duotone')}</button>
      <button class="tile save" data-act="save" title="Save (Ctrl+S)">${icon('floppy-disk', 'duotone')}</button>
      <button class="tile print" data-act="print" title="Print (Ctrl+P)">${icon('printer', 'duotone')}</button>
      <span class="sep"></span>
      <button class="run" data-act="run" title="Run Mplus (Alt+R)">${icon('play', 'duotone')}<span>Run</span></button>
      <span class="sep"></span>
      <button class="tile plot" data-act="plots" title="View plots in the Mplus Editor (Alt+V)">${icon('chart-line', 'duotone')}</button>
      <button class="tile diag" data-act="diagram" title="View diagram (Alt+D)">${icon('graph', 'duotone')}</button>
      <span class="sep"></span>
      <button class="tile export" data-act="export" title="Export for sharing: full input and data that run in plain Mplus (Ctrl+E)">${icon('export', 'duotone')}</button>
      <button class="tile lavaan" data-act="lavaan" title="Convert a lavaan model to Mplus">${icon('swap', 'duotone')}</button>
      <span class="grow"></span>
      <button class="tile view" data-act="toggle-files" id="r-files" title="Files (Ctrl+Shift+E)" aria-pressed="false">${icon('folder-simple', 'duotone')}</button>
      <button class="tile view" data-act="toggle-vars" id="r-vars" title="Variables (Ctrl+Shift+V)" aria-pressed="false">${icon('table', 'duotone')}</button>
      <span class="sep"></span>
      <button class="pill" data-act="mplus-location" id="mplus"></button>
      <button class="tile help" data-act="help-guide" title="Mplus User's Guide (F1)">${icon('question', 'duotone')}</button>
    </header>
    <main class="work">
      <section class="side" id="files"></section>
      <div class="gutter-v" data-split="files"></div>
      <div class="center">
        <section class="pane ed">
          <div class="head" id="tabs"></div>
          <div id="bar"></div>
          <div id="editor" style="flex:1;overflow:hidden"></div>
          <div class="start" id="start" hidden></div>
        </section>
        <div class="gutter-h" data-split="output"></div>
        <section class="pane outp" id="outp">
          <div class="head" id="outhead"></div>
          <div class="obody">
            <nav class="outline" id="outline" aria-label="Output sections"></nav>
            <div id="output" class="out"></div>
          </div>
        </section>
      </div>
      <div class="gutter-v" data-split="vars"></div>
      <section class="side right" id="vars"></section>
    </main>
    <footer class="status" id="status"></footer>
  </div>`
  // Toolbar buttons and output chips don't take the focus, so typing stays in the editor
  // (and Enter doesn't press the last button again).
  document.addEventListener('mousedown', (e) => {
    if ((e.target as HTMLElement).closest('header.bar button, #outhead button')) e.preventDefault()
  })
  document.addEventListener('click', (e) => {
    const b = (e.target as HTMLElement).closest('[data-act]') as HTMLElement | null
    if (b && !(b as HTMLButtonElement).disabled) act(b.dataset.act!, b)
  })
  splitters()
  tooltips()
}

// Hover explanations: anything with data-tip shows it in a small card, quickly.
function tooltips() {
  const tip = document.createElement('div')
  tip.className = 'tip'
  tip.setAttribute('aria-hidden', 'true')
  document.body.appendChild(tip)
  let timer = 0
  let on: HTMLElement | null = null
  const hide = () => { clearTimeout(timer); on = null; tip.classList.remove('show') }
  document.addEventListener('mouseover', (e) => {
    const t = (e.target as HTMLElement).closest<HTMLElement>('[data-tip]')
    if (t === on) return
    hide()
    if (!t) return
    on = t
    timer = window.setTimeout(() => {
      tip.textContent = t.dataset.tip!
      const r = t.getBoundingClientRect()
      tip.classList.add('show')
      const w = tip.offsetWidth, h = tip.offsetHeight
      const left = Math.max(8, Math.min(r.left + r.width / 2 - w / 2, innerWidth - w - 8))
      const top = r.bottom + 6 + h > innerHeight - 8 ? r.top - h - 6 : r.bottom + 6
      tip.style.left = left + 'px'
      tip.style.top = top + 'px'
    }, 180)
  })
  document.addEventListener('scroll', hide, true)
  document.addEventListener('mousedown', hide)
}

// ---------- editors ----------

const fontC = new Compartment()
const look = EditorView.theme({
  '&': { backgroundColor: 'var(--panel)', color: 'var(--ink)' },
  '.cm-gutters': { backgroundColor: 'var(--panel)', color: 'var(--faint)', border: 'none' },
  '.cm-activeLine': { backgroundColor: 'color-mix(in srgb, var(--hover) 70%, transparent)' },
  '.cm-activeLineGutter': { backgroundColor: 'transparent', color: 'var(--ink)' },
  '.cm-cursor, .cm-dropCursor': { borderLeftColor: 'var(--ink)' },
  '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground': { backgroundColor: 'var(--sel)' },
  '.cm-panels': { backgroundColor: 'var(--panel-2)', color: 'var(--ink)' },
  '.cm-tooltip': { backgroundColor: 'var(--panel)', color: 'var(--ink)' },
  '.cm-tooltip-autocomplete ul li[aria-selected]': { backgroundColor: 'var(--accent-pale)', color: 'var(--ink)' },
  '.cm-searchMatch': { backgroundColor: 'color-mix(in srgb, var(--amber) 35%, transparent)' },
  '.cm-completionDetail': { fontStyle: 'normal', color: 'var(--soft)', marginLeft: 'auto', paddingLeft: '14px' },
  '.cm-completionLabel': { fontFamily: 'var(--mono)', fontWeight: '600' },
})
const fontTheme = (px: number) => EditorView.theme({ '&': { fontSize: px + 'px' } })

// The amber line at column 90: Mplus reads 90 characters, Ninety wraps the rest.
const ruler = ViewPlugin.fromClass(class {
  el: HTMLElement
  constructor(readonly view: EditorView) {
    this.el = document.createElement('div')
    this.el.className = 'cm-ruler'
    view.scrollDOM.appendChild(this.el)
    this.place()
    this.ro = new ResizeObserver(() => this.place())
    this.ro.observe(view.scrollDOM)
    this.ro.observe(view.contentDOM)
  }
  ro: ResizeObserver
  place() {
    const v = this.view
    const left = v.contentDOM.offsetLeft + 90 * v.defaultCharacterWidth + (parseFloat(getComputedStyle(v.contentDOM.querySelector('.cm-line') ?? v.contentDOM).paddingLeft) || 6)
    this.el.style.left = left + 'px'
    this.el.style.height = '0'
    this.el.style.height = v.scrollDOM.scrollHeight + 'px'
  }
  update() { requestAnimationFrame(() => this.place()) }
  destroy() { this.ro.disconnect(); this.el.remove() }
})

let editor: EditorView
let output: EditorView

function editorExtensions(): Extension[] {
  return [
    look, lineNumbers(), highlightActiveLine(), highlightActiveLineGutter(), drawSelection(), history(), bracketMatching(), closeBrackets(),
    indentUnit.of('  '), EditorState.tabSize.of(2),
    mplus, ruler, search({ top: true }),
    autocompletion({ override: [completions(() => cur()?.data?.vars ?? [])], icons: false, activateOnTyping: true }),
    placeholder('TITLE: My model\nDATA: FILE = mydata.sav;\nMODEL: f BY y1-y4;'),
    keymap.of([...completionKeymap, ...searchKeymap, ...historyKeymap, ...defaultKeymap, indentWithTab, { key: 'Mod-/', run: toggleComment }]),
    fontC.of(fontTheme(S.fontSize)),
    EditorView.contentAttributes.of({ 'aria-label': 'Mplus input' }),
    mplusLinter(async (text) => { const d = cur(); return d && !d.outOnly ? api.lint(d.path, text) : null }),
    mplusHover(() => cur()?.data?.vars ?? []), assistTheme,
    EditorView.updateListener.of((u) => {
      if (u.docChanged) onEdit(u)
      if (u.selectionSet || u.docChanged || u.transactions.some((t) => t.effects.length)) status()
    }),
    EditorView.domEventHandlers({ paste: () => { setTimeout(checkPaste, 0) } }),
  ]
}

const flash = StateEffect.define<number | null>()
const flashField = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(deco, tr) {
    for (const e of tr.effects) if (e.is(flash)) {
      if (e.value == null) return Decoration.none
      const line = tr.state.doc.line(Math.min(e.value, tr.state.doc.lines))
      return Decoration.set([Decoration.line({ class: 'cm-flash' }).range(line.from)])
    }
    return deco
  },
  provide: (f) => EditorView.decorations.from(f),
})

// The view a command applies to: the output when it has (or last had) the focus.
let outputLast = false
const lastView = () => (outputLast && cur()?.out ? output : editor)
document.addEventListener('focusin', (e) => { const t = e.target as HTMLElement; if (t.closest('#output')) outputLast = true; else if (t.closest('#editor')) outputLast = false })
document.addEventListener('contextmenu', (e) => { const t = e.target as HTMLElement; if (t.closest('#output')) outputLast = true; else if (t.closest('#editor')) outputLast = false }, true)

function makeEditors() {
  editor = new EditorView({ parent: $('#editor'), state: EditorState.create({ extensions: editorExtensions() }) })
  output = new EditorView({
    parent: $('#output'),
    state: EditorState.create({ extensions: outputExtensions('') }),
  })
}

// A small (i) after each heading in the output that has an explanation.
class InfoWidget extends WidgetType {
  constructor(readonly tip: string) { super() }
  eq(o: InfoWidget) { return o.tip === this.tip }
  toDOM() {
    const el = document.createElement('i')
    el.className = 'ti cm-ti'
    el.dataset.tip = this.tip
    el.setAttribute('role', 'img')
    el.setAttribute('aria-label', this.tip)
    el.innerHTML = icon('info', 'regular', 'i s')
    return el
  }
  ignoreEvent() { return true }
}

function infoMarks(text: string): Extension {
  const doc = EditorState.create({ doc: text }).doc
  const marks = outline(text).filter((s) => s.tip && s.line <= doc.lines)
    .map((s) => Decoration.widget({ widget: new InfoWidget(s.tip), side: 1 }).range(doc.line(s.line).to))
  return EditorView.decorations.of(Decoration.set(marks, true))
}

function outputExtensions(text: string): Extension[] {
  return [infoMarks(text), 
    look, EditorState.readOnly.of(true), EditorView.editable.of(false), drawSelection(), mplusOut, search({ top: true }),
    keymap.of([...searchKeymap, ...defaultKeymap]), fontC.of(fontTheme(S.fontSize - 0.5)), flashField,
    EditorView.contentAttributes.of({ tabindex: '0', 'aria-label': 'Mplus output' }),
    EditorState.allowMultipleSelections.of(false),
    EditorView.updateListener.of((u) => { if (u.viewportChanged) outSectionSync() }),
  ].concat(text ? [] : [])
}

function newState(text: string): EditorState {
  return EditorState.create({ doc: text, extensions: editorExtensions() })
}

// ---------- documents ----------

// Opening an .out shows its output full size, with the input in its tab behind it;
// an output without its input opens on its own.
async function openPath(path: string) {
  const asOutput = /\.out$/i.test(path)
  if (asOutput) {
    const inp = path.replace(/\.out$/i, '.inp')
    if (S.folder.some((e) => e.path.toLowerCase() === inp.toLowerCase()) || (await api.exists(inp))) path = inp
  }
  S.outMax = asOutput
  const have = S.docs.find((d) => d.path.toLowerCase() === path.toLowerCase())
  if (have) return activate(have.id)
  try {
    const r = await api.readDoc(path)
    const blank = S.docs.length === 1 && !S.docs[0].path && !S.docs[0].state.doc.length ? S.docs[0] : null
    const outOnly = /\.out$/i.test(r.path)
    const d: Doc = { id: S.nextId++, path: r.path, name: base(r.path), state: newState(r.text), saved: r.text, out: r.out, outPath: r.outPath, outTime: r.outTime, plots: r.plots, data: null, dataKey: '', section: firstStop(outline(r.out))?.line ?? 0, outOnly }
    if (blank) S.docs.splice(S.docs.indexOf(blank), 1, d)
    else S.docs.push(d)
    activate(d.id)
    if (!outOnly) loadData(d)
  } catch (e) { toast(errText(e)) }
}

function newDoc() {
  const d: Doc = { id: S.nextId++, path: '', name: 'Untitled.inp', state: newState(''), saved: '', out: '', outPath: '', outTime: 0, plots: false, data: null, dataKey: '', section: 0, outOnly: false }
  S.docs.push(d)
  activate(d.id)
  editor.focus()
}

function activate(id: number) {
  const prev = cur()
  if (prev) prev.state = editor.state
  S.active = id
  const d = cur()
  S.bar = null
  if (d) {
    editor.setState(d.state)
    setOutput(d)
    if (d.path && dirOf(d.path) !== S.folderDir) loadFolder(dirOf(d.path))
  }
  render()
  if (d) editor.focus()
}

async function closeDoc(id: number) {
  const d = S.docs.find((x) => x.id === id)
  if (!d) return
  if (d.id === S.active) d.state = editor.state
  if (isDirty(d)) {
    const r = await ask(`Save changes to ${d.name}?`, '', [['save', 'Save', true], ['discard', "Don't save"], ['cancel', 'Cancel']])
    if (r === 'cancel' || !r) return
    if (r === 'save' && !(await save(d))) return
  }
  const i = S.docs.indexOf(d)
  S.docs.splice(i, 1)
  if (S.active === id) {
    const next = S.docs[Math.min(i, S.docs.length - 1)]
    S.active = -1
    if (next) activate(next.id)
  }
  render()
}

async function save(d = cur(), as = false): Promise<boolean> {
  if (!d || d.outOnly) return false
  if (d.id === S.active) d.state = editor.state
  let p = d.path
  if (!p || as) {
    p = await api.saveDialog(d.path ? base(d.path) : 'model.inp')
    if (!p) return false
  }
  const text = d.state.doc.toString()
  try {
    await api.saveDoc(p, text)
  } catch (e) { toast(errText(e)); return false }
  const moved = p !== d.path
  d.path = p
  d.name = base(p)
  d.saved = text
  if (moved) { d.outPath = p.replace(/\.inp$/i, '.out'); loadFolder(dirOf(p)) }
  render()
  if (moved || dataKey(text) !== d.dataKey) loadData(d)
  return true
}

// ---------- data ----------

const dataKey = (text: string) => (text.match(/^[^!\n]*\bFILE\s*(=|IS)\s*([^;\n]+)/im)?.[2] ?? '').trim() + '|' + (/^[^!\n]*\bNAMES\s*(=|ARE)/im.test(text) ? 'n' : '')

async function loadData(d: Doc) {
  const text = d.id === S.active ? editor.state.doc.toString() : d.state.doc.toString()
  d.dataKey = dataKey(text)
  if (!d.path) { d.data = null; renderVars(); return }
  try {
    d.data = await api.data(d.path, text)
  } catch (e) { d.data = { path: '', name: '', rows: 0, vars: null, converted: false, error: errText(e) } }
  if (d.id === S.active) { renderVars(); markUsed(d) }
}

let dataTimer = 0
function onEdit(u: { state: EditorState }) {
  const d = cur()
  if (!d) return
  d.state = u.state
  renderTabs()
  api.setDirty(S.docs.some(isDirty))
  clearTimeout(dataTimer)
  dataTimer = window.setTimeout(() => {
    if (dataKey(u.state.doc.toString()) !== d.dataKey) loadData(d)
    else markUsed(d)
  }, 700)
}

// markUsed updates the dots in the variables list from the model, without the Go side.
function markUsed(d: Doc) {
  if (!d.data?.vars) return
  const text = editor.state.doc.toString().split('\n').map((l) => l.replace(/!.*$/, '')).join('\n')
  const model = text.split(/^\s*(?=[A-Za-z]+[^:\n]*:)/m).filter((s) => !/^\s*(TITLE|DATA)\b/i.test(s)).join('\n')
  const words = new Set((model.match(/[A-Za-z_][\w.]*/g) ?? []).map((w) => w.toUpperCase()))
  const ranges = model.match(/[A-Za-z_]\w*?\d+\s*-\s*[A-Za-z_]\w*?\d+/g) ?? []
  const names = d.data.vars.map((v) => v.name.toUpperCase())
  const inRange = new Set<string>()
  for (const r of ranges) {
    const [a, b] = r.split('-').map((x) => x.trim().toUpperCase())
    const i = names.indexOf(a), j = names.indexOf(b)
    if (i >= 0 && j >= i) names.slice(i, j + 1).forEach((n) => inRange.add(n))
  }
  let changed = false
  for (const v of d.data.vars) {
    const u = !v.text && (words.has(v.name.toUpperCase()) || inRange.has(v.name.toUpperCase()) || (!!v.original && words.has(v.original.toUpperCase())))
    if (!!v.used !== u) { v.used = u; changed = true }
  }
  if (changed) renderVars()
}

// ---------- run ----------

async function run(force = false) {
  if (cur()?.outOnly) return
  const d = cur()
  if (!d) return
  if (S.running) return api.stop()
  if (!S.init.mplus) { S.bar = { kind: 'error', msg: 'mplus' }; renderBar(); return }
  if ((isDirty(d) || !d.path) && !(await save(d))) return
  const text = editor.state.doc.toString()
  S.bar = null
  renderBar()
  const r = await api.run(d.path, text, S.init.mplus, force)
  if (r.error === 'mplus-missing') { S.bar = { kind: 'error', msg: 'mplus' }; renderBar(); return }
  if (r.error) { S.bar = { kind: 'error', msg: r.error }; renderBar(); return }
  if (r.questions?.length) { S.bar = { kind: 'question', q: r.questions[0] }; renderBar(); return }
  const errs = (r.problems ?? []).filter((p) => p.level === 'error')
  if (!r.started && errs.length) { S.bar = { kind: 'problems', problems: errs }; renderBar(); return }
  S.running = true
  S.runStart = Date.now()
  S.runLog = ''
  render()
  tick()
}

function tick() {
  if (!S.running) return
  status()
  setTimeout(tick, 250)
}

function onRunDone(r: { path: string; out: string; outPath: string; seconds: number; stopped: boolean; error?: string; plots: boolean }) {
  S.running = false
  const d = S.docs.find((x) => x.path.toLowerCase() === r.path.toLowerCase()) ?? cur()
  if (d && r.out) {
    d.out = r.out
    d.outPath = r.outPath || d.outPath
    d.outTime = Date.now()
    d.plots = r.plots
    d.section = firstStop(outline(r.out))?.line ?? 0
    if (d.id === S.active) setOutput(d, true)
    loadData(d)
  }
  S.lastRun = r.stopped ? 'Stopped' : r.error ? 'Mplus stopped without output' : `Ran in ${r.seconds < 10 ? r.seconds.toFixed(1) : Math.round(r.seconds)} s`
  if (r.error && !r.stopped) { S.bar = { kind: 'error', msg: r.error }; renderBar() }
  if (!S.layout.output && r.out) S.layout.output = true
  render()
  if (S.folderDir) loadFolder(S.folderDir)
}

// ---------- output ----------

function setOutput(d: Doc, jump = false) {
  S.items = outline(d.out)
  output.setState(EditorState.create({ doc: d.out, extensions: outputExtensions(d.out) }))
  renderOutHead()
  renderOutline()
  if (d.section) requestAnimationFrame(() => jumpTo(d.section, jump))
}

function jumpTo(line: number, highlight = true) {
  const d = cur()
  if (!d || !line) return
  d.section = line
  const l = output.state.doc.line(Math.min(line, output.state.doc.lines))
  output.dispatch({ effects: [EditorView.scrollIntoView(l.from, { y: 'start', yMargin: 8 }), ...(highlight ? [flash.of(line)] : [])] })
  if (highlight) setTimeout(() => output.dispatch({ effects: flash.of(null) }), 1400)
  markOutline()
}

// The outline follows the output as it scrolls.
let syncTimer = 0
function outSectionSync() {
  clearTimeout(syncTimer)
  syncTimer = window.setTimeout(() => {
    const d = cur()
    if (!d?.out) return
    const top = output.lineBlockAtHeight(output.scrollDOM.scrollTop + 10)
    const line = output.state.doc.lineAt(top.from).number
    let on = 0
    for (const s of S.items) if (!s.tone && s.line <= line + 2) on = s.line
    if (on && on !== d.section) { d.section = on; markOutline() }
  }, 60)
}

// ---------- rendering ----------

function render() {
  renderTabs()
  renderToolbar()
  renderBar()
  renderVars()
  renderFiles()
  renderOutHead()
  renderLayout()
  status()
  const d = cur()
  api.setTitle(d ? `${d.name}${isDirty(d) ? ' •' : ''} — Ninety` : 'Ninety')
  menuState()
}

// The menu bar shows check marks for what is visible and greys out what doesn't apply.
let menuTimer = 0
function menuState() {
  clearTimeout(menuTimer)
  menuTimer = window.setTimeout(() => {
    const d = cur(), L = S.layout
    api.setMenuState({
      Files: L.files, Vars: L.vars, Output: L.output, OutMax: !!d?.out && (S.outMax || !!d?.outOnly), Outline: !L.outlineHidden,
      HasDoc: !!d, CanSave: !!d && !d.outOnly, CanRun: !!d && !d.outOnly && !!S.init.mplus, Running: S.running,
      HasOut: !!d?.out, Plots: !!d?.plots, CanExport: !!d?.path && !d.outOnly, OutOnly: !!d?.outOnly,
      Recent: S.init.recent ?? [], Tabs: S.docs.map((x) => ({ id: x.id, name: x.name, active: x.id === S.active })),
    })
  }, 30)
}

// Help > Keyboard shortcuts: every shortcut in one place, as Windows asks.
function shortcutsDialog() {
  const rows: [string, string][] = [
    ['Run Mplus', 'Alt+R or F5'], ['View plots', 'Alt+V'], ['View diagram', 'Alt+D'],
    ['New, open, save', 'Ctrl+N, Ctrl+O, Ctrl+S'], ['Save as', 'Ctrl+Shift+S'], ['Export for sharing', 'Ctrl+E'], ['Close tab', 'Ctrl+W'],
    ['Find, find next, find previous', 'Ctrl+F, F3, Shift+F3'], ['Next problem', 'F8'], ['Replace', 'Ctrl+H'], ['Go to line', 'Ctrl+G'], ['Comment or uncomment lines', 'Ctrl+/'],
    ['Files, variables, output', 'Ctrl+Shift+E, Ctrl+Shift+V, Ctrl+J'], ['Output full size', 'Ctrl+Shift+O'],
    ['Next and previous tab', 'Ctrl+Tab, Ctrl+Shift+Tab'], ['Zoom in, out, reset', 'Ctrl+=, Ctrl+-, Ctrl+0'], ['Mplus User\'s Guide', 'F1'],
  ]
  return ask('Keyboard shortcuts', '', [['ok', 'Close', true]], `<table class="keys">${rows.map(([a, k]) => `<tr><td>${esc(a)}</td><td><kbd>${k.split(', ').map(esc).join('</kbd>, <kbd>')}</kbd></td></tr>`).join('')}</table>`)
}

function renderLayout() {
  const L = S.layout
  const files = $('#files'), vars = $('#vars'), outp = $('#outp')
  const hasDoc = !!cur()
  files.style.display = L.files ? '' : 'none'
  files.style.width = L.filesW + 'px'
  const withVars = L.vars && hasDoc && !cur()?.outOnly
  vars.style.display = withVars ? '' : 'none'
  vars.style.width = L.varsW + 'px'
  ;($('[data-split=files]')).style.display = L.files ? '' : 'none'
  ;($('[data-split=vars]')).style.display = withVars ? '' : 'none'
  const d = cur()
  const max = !!d?.out && (S.outMax || !!d?.outOnly)
  const showOut = (L.output || max) && hasDoc && !!d?.out
  outp.style.display = showOut ? '' : 'none'
  ;($('[data-split=output]')).style.display = showOut && !max ? '' : 'none'
  outp.style.height = max ? '' : L.outputPct + '%'
  outp.classList.toggle('max', max)
  $('.pane.ed').classList.toggle('collapsed', max)
  $('#editor').style.display = hasDoc && !max ? '' : 'none'
  $('#tabs').style.display = hasDoc ? '' : 'none'
  const start = $('#start')
  start.hidden = hasDoc
  if (!hasDoc) renderStart()
  $('#r-files').setAttribute('aria-pressed', String(L.files))
  $('#r-vars').setAttribute('aria-pressed', String(L.vars))
  ;($('#r-vars') as HTMLButtonElement).disabled = !hasDoc || !!cur()?.outOnly
}

function renderTabs() {
  $('#tabs').innerHTML = S.docs.map((d) => `
    <div class="tab${d.id === S.active ? ' on' : ''}${isDirty(d) ? ' dirty' : ''}" data-tab="${d.id}" title="${esc(d.path || d.name)}" style="--custom-contextmenu-data: ${d.id}">
      <span>${esc(d.name)}</span><button class="x" data-close="${d.id}" aria-label="Close ${esc(d.name)}">${icon('x')}</button>
    </div>`).join('')
  $('#tabs').querySelectorAll<HTMLElement>('.tab').forEach((t) => {
    t.onmousedown = (e) => {
      const c = (e.target as HTMLElement).closest('[data-close]') as HTMLElement | null
      if (c) { e.preventDefault(); closeDoc(+c.dataset.close!); return }
      if (e.button === 1) { e.preventDefault(); closeDoc(+t.dataset.tab!); return }
      activate(+t.dataset.tab!)
    }
  })
}

function renderToolbar() {
  const d = cur()
  const run = $('.run')
  run.classList.toggle('stop', S.running)
  run.innerHTML = S.running ? `${icon('stop', 'duotone')}<span>Stop</span>` : `${icon('play', 'duotone')}<span>Run</span>`
  run.title = S.running ? 'Stop Mplus' : 'Run Mplus (Alt+R)'
  ;(run as HTMLButtonElement).disabled = !d
  const has = !!d?.out
  ;($('[data-act=plots]') as HTMLButtonElement).disabled = !d?.plots
  ;($('[data-act=diagram]') as HTMLButtonElement).disabled = !has
  ;($('[data-act=export]') as HTMLButtonElement).disabled = !d?.path || d.outOnly
  ;($('[data-act=save]') as HTMLButtonElement).disabled = !d || d.outOnly
  ;($('[data-act=run]') as HTMLButtonElement).disabled = !d || d.outOnly
  ;($('[data-act=print]') as HTMLButtonElement).disabled = !d
  const m = $('#mplus')
  m.className = 'pill' + (S.init.mplus ? '' : ' missing')
  m.innerHTML = S.init.mplus ? `<i></i>${esc(S.init.mplusName || 'Mplus')}` : `<i></i>Find Mplus`
  m.title = S.init.mplus || 'Ninety could not find Mplus. Choose where it is.'
}

function renderBar() {
  const el = $('#bar')
  const b = S.bar
  if (!b) { el.innerHTML = ''; return }
  if (b.kind === 'question') {
    const vars = b.q.vars.slice(0, 4).map((v) => `<code>${esc(v)}</code>`).join(', ') + (b.q.vars.length > 4 ? ` and ${b.q.vars.length - 4} more` : '')
    el.innerHTML = `<div class="ask">${icon('warning-circle', 'regular', 'i l')}
      <div class="msg"><div><b>${fmtNum(b.q.code)}</b> appears in ${b.q.rows} row${b.q.rows === 1 ? '' : 's'} of ${vars}. Is it a missing-data code?</div></div>
      <button class="btn p" data-act="answer-missing">Missing</button><button class="btn" data-act="answer-value">A real value</button></div>`
  } else if (b.kind === 'problems') {
    // The same message on several lines is shown once, with its line numbers.
    const groups: { msg: string; lines: number[] }[] = []
    for (const p of b.problems) {
      const g = groups.find((x) => x.msg === p.msg)
      if (g) { if (p.line) g.lines.push(p.line) } else groups.push({ msg: p.msg, lines: p.line ? [p.line] : [] })
    }
    const where = (ls: number[]) => ls.length ? `<span class="ln">${ls.length === 1 ? 'Line' : 'Lines'} ${ls.slice(0, 6).join(', ')}${ls.length > 6 ? '…' : ''}</span>` : ''
    el.innerHTML = `<div class="ask err">${icon('warning', 'regular', 'i l')}
      <div class="msg">${groups.slice(0, 4).map((g) => g.lines.length ? `<button data-line="${g.lines[0]}">${where(g.lines)}${fmtMsg(g.msg)}</button>` : `<div>${fmtMsg(g.msg)}</div>`).join('')}${groups.length > 4 ? `<div>${groups.length - 4} more</div>` : ''}</div>
      <button class="btn" data-act="run-anyway">Run anyway</button><button class="btn" data-act="dismiss">Close</button></div>`
    el.querySelectorAll<HTMLElement>('[data-line]').forEach((x) => (x.onclick = () => goLine(+x.dataset.line!)))
  } else if (b.kind === 'lavaan') {
    el.innerHTML = `<div class="ask info">${icon('tree-structure', 'regular', 'i l')}
      <div class="msg"><div>This looks like lavaan syntax.</div></div>
      <button class="btn p" data-act="lavaan-convert">Convert to Mplus</button><button class="btn" data-act="dismiss">Keep</button></div>`
  } else if (b.kind === 'error') {
    if (b.msg === 'mplus') el.innerHTML = `<div class="ask">${icon('warning-circle', 'regular', 'i l')}
      <div class="msg"><div>Ninety can't find Mplus on this computer.</div></div>
      <button class="btn p" data-act="mplus-location">Choose Mplus</button><button class="btn" data-act="help-mplus">Get Mplus</button></div>`
    else el.innerHTML = `<div class="ask err">${icon('warning', 'regular', 'i l')}<div class="msg"><div>${esc(b.msg)}</div></div><button class="btn" data-act="dismiss">Close</button></div>`
  }
}

const fmtNum = (x: number) => (x < 0 ? '−' + String(-x) : String(x))
const fmtMsg = (m: string) => esc(m).replace(/\b([A-Za-z_][A-Za-z0-9_]{0,7})\b(?= (holds|is the|is not in|has the))/g, '<code>$1</code>')

function goLine(n: number) {
  const line = editor.state.doc.line(Math.min(Math.max(1, n), editor.state.doc.lines))
  editor.dispatch({ selection: { anchor: line.from, head: line.to }, scrollIntoView: true })
  editor.focus()
}

function renderVars() {
  const el = $('#vars')
  const d = cur()
  if (!d) { el.innerHTML = ''; return }
  const data = d.data
  if (!data) {
    el.innerHTML = `<div class="empty">${d.path ? '' : '<p>Save the input to read its data file.</p>'}
      <button class="btn" data-act="choose-data" ${d.path ? '' : 'disabled'}>${icon('database', 'regular', 'i s')} Choose data file</button></div>`
    return
  }
  const vars = data.vars ?? []
  const f = S.varFilter.toLowerCase()
  const shown = f ? vars.filter((v) => v.name.toLowerCase().includes(f) || (v.label ?? '').toLowerCase().includes(f) || (v.original ?? '').toLowerCase().includes(f)) : vars
  const rows = data.rows > 0 ? `${data.rows.toLocaleString('en')} rows` : ''
  const notes = (data.notes ?? []).join(' ')
  el.innerHTML = `<div class="src">
      <div class="file">${icon('database', 'regular', 'i s')}<b title="${esc(data.path)}${notes ? '\n' + esc(notes) : ''}">${esc(data.name)}</b><span class="n">${rows}</span>
      <button data-act="choose-data" title="Choose another data file">${icon('folder-open', 'regular', 'i s')}</button></div>
      ${vars.length > 12 ? `<label class="search">${icon('magnifying-glass', 'regular', 'i s')}<input id="vf" placeholder="Search variables" value="${esc(S.varFilter)}" spellcheck="false"></label>` : ''}
    </div>
    ${data.error ? `<div class="dataerr">${data.error === 'not found' ? `${esc(data.name)} isn't there.` : esc(data.error)}</div>` : ''}
    ${data.converted ? '' : `<div class="empty"><p>Mplus reads ${esc(data.name)} as it is.</p></div>`}
    <div class="vl">${shown.map(varRow).join('')}</div>`
  const vf = el.querySelector<HTMLInputElement>('#vf')
  if (vf) {
    vf.oninput = () => { S.varFilter = vf.value; const pos = vf.selectionStart; renderVars(); const n = $<HTMLInputElement>('#vf'); n.focus(); n.setSelectionRange(pos, pos) }
  }
  el.querySelectorAll<HTMLElement>('.v[data-name]').forEach((r) => (r.onclick = () => insertName(r.dataset.name!)))
}

function varRow(v: VarInfo): string {
  const vl = (v.valueLabels ?? []).slice().sort((a, b) => a.Value - b.Value).map((l) => `${fmtNum(l.Value)} = ${l.Label}`)
  const tip = [v.label, v.original ? `In the file: ${v.original}` : '', vl.join('\n'), v.missing ? `Missing in the file: ${v.missing}` : '', v.text ? 'Holds text, so Mplus can’t use it.' : ''].filter(Boolean).join('\n')
  return `<div class="v${v.used ? ' used' : ''}${v.text ? ' text' : ''}" ${v.text ? '' : `data-name="${esc(v.name)}"`} title="${esc(tip)}">
    <i class="dot"></i><code>${esc(v.name)}</code><span>${esc(v.label || '')}${v.original ? `<small>${esc(v.original)}</small>` : ''}${v.text ? '<small>text</small>' : ''}</span></div>`
}

function insertName(name: string) {
  const { from, to } = editor.state.selection.main
  const before = editor.state.sliceDoc(Math.max(0, from - 1), from)
  const text = (before && !/\s|\(|\[/.test(before) ? ' ' : '') + name
  editor.dispatch({ changes: { from, to, insert: text }, selection: { anchor: from + text.length } })
  editor.focus()
}

async function loadFolder(dir: string) {
  S.folderDir = dir
  S.folder = (await api.folder(dir)) ?? []
  renderFiles()
}

function renderFiles() {
  const el = $('#files')
  if (!S.layout.files) return
  const d = cur()
  const ic = { inp: 'file-text', out: 'file', data: 'database', dir: 'folder-simple' } as const
  el.innerHTML = `<div class="head"><span class="title" title="${esc(S.folderDir)}">${esc(base(S.folderDir) || 'Files')}</span></div>
    <div class="fl">${S.folder.map((e, i) => `<div style="--custom-contextmenu-data: ${i}" class="f ${e.kind}${d && e.path.toLowerCase() === d.path.toLowerCase() ? ' on' : ''}" data-path="${esc(e.path)}" data-kind="${e.kind}" title="${esc(e.name)}">${icon(ic[e.kind])}<span>${esc(e.name)}</span></div>`).join('')}</div>`
  el.querySelectorAll<HTMLElement>('.f').forEach((f) => { const h = (ev: MouseEvent) => {
    const k = f.dataset.kind, p = f.dataset.path!
    if (k === 'inp' || k === 'out') openPath(p)
    else if (k === 'dir') loadFolder(p)
    else if (k === 'data' && ev.type === 'dblclick') setDataFile(p)
    else if (k === 'data') toast('Double-click to use it as the data file of this input')
  }; f.onclick = h; f.ondblclick = h })
}

function renderOutHead() {
  const d = cur()
  const el = $('#outhead')
  if (!d?.out) { el.innerHTML = ''; return }
  const alerts = S.items.filter((s) => s.tone)
  const when = d.outTime ? new Date(d.outTime).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : ''
  el.innerHTML = `<span class="title">Output</span>${alerts.map((s) => `<button class="chip ${s.tone}" data-line="${s.line}">${icon('warning', 'regular', 'i s')}${esc(s.label)}</button>`).join('')}
    <span class="grow"></span><span class="meta">${esc(base(d.outPath))}${when ? ' · ' + when : ''}</span>
    <button class="hb" data-act="toggle-outmax" title="${S.outMax ? 'Back to the input (Ctrl+Shift+O)' : 'Output full size (Ctrl+Shift+O)'}" ${d.outOnly ? 'disabled' : ''}>${icon(S.outMax ? 'arrows-in-simple' : 'arrows-out-simple')}</button>`
  el.querySelectorAll<HTMLElement>('[data-line]').forEach((b) => (b.onclick = () => jumpTo(+b.dataset.line!)))
  el.ondblclick = (e) => { if (!(e.target as HTMLElement).closest('button') && !d.outOnly) act('toggle-outmax') }
}

// The outline lists the headings of the output; folded, it leaves a narrow strip.
function renderOutline() {
  const el = $('#outline')
  const hidden = !!S.layout.outlineHidden
  el.classList.toggle('folded', hidden)
  if (hidden) {
    el.innerHTML = `<button class="fold" data-act="toggle-outline" title="Show the sections">${icon('caret-right')}</button>`
    return
  }
  el.innerHTML = `<div class="ohead"><span>Sections</span><button class="fold" data-act="toggle-outline" title="Hide the sections">${icon('caret-left')}</button></div>
    <div class="olist">${S.items.filter((s) => !s.tone).map((s) => `<div class="oi l${s.level}" data-line="${s.line}"><span>${esc(s.label)}</span>${s.tip ? `<i class="ti" role="img" aria-label="${esc(s.tip)}" data-tip="${esc(s.tip)}">${icon('info', 'regular', 'i s')}</i>` : ''}</div>`).join('')}</div>`
  el.querySelectorAll<HTMLElement>('.oi').forEach((o) => (o.onclick = () => jumpTo(+o.dataset.line!)))
  markOutline()
}

function markOutline() {
  const d = cur()
  const on = $('#outline').querySelector('.oi.on')
  const next = $('#outline').querySelector<HTMLElement>(`.oi[data-line="${d?.section ?? 0}"]`)
  if (on === next) return
  on?.classList.remove('on')
  if (next) { next.classList.add('on'); next.scrollIntoView({ block: 'nearest' }) }
}

function renderStart() {
  const recent = S.init.recent ?? []
  $('#start').innerHTML = `<div class="box">
    <div class="row"><button class="btn p" data-act="new">${icon('file-plus')} New input</button><button class="btn" data-act="open">${icon('folder-open')} Open…</button></div>
    ${recent.length ? `<h2>Recent</h2><div class="recent">${recent.map((p) => `<button data-recent="${esc(p)}"><span>${esc(base(p))}</span><small>${esc(dirOf(p))}</small></button>`).join('')}</div>` : ''}
  </div>`
  $('#start').querySelectorAll<HTMLElement>('[data-recent]').forEach((b) => (b.onclick = () => openPath(b.dataset.recent!)))
}

function status() {
  const el = $('#status')
  if (!el) return
  const d = cur()
  let left = ''
  if (S.running) {
    const s = Math.floor((Date.now() - S.runStart) / 1000)
    left = `<span class="busy">${icon('circle-notch', 'regular', 'i s')}Mplus is running · ${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}${S.runLog ? ' · ' + esc(S.runLog) : ''}</span>`
  } else if (S.lastRun) left = `<span class="ok"><i></i>${esc(S.lastRun)}</span>`
  let pos = ''
  if (d && editor) {
    const h = editor.state.selection.main.head
    const line = editor.state.doc.lineAt(h)
    pos = `Ln ${line.number}, Col ${h - line.from + 1}`
  }
  let errs = 0, warns = 0
  if (d && editor) forEachDiagnostic(editor.state, (x) => { if (x.severity === 'error') errs++; else warns++ })
  const probs = errs + warns ? `<button class="probs" data-act="next-problem" title="Go to the next problem (F8)">${errs ? `${icon('warning', 'regular', 'i s')}${errs}` : ''}${warns ? `${icon('warning-circle', 'regular', 'i s')}${warns}` : ''}</button>` : ''
  el.innerHTML = `${left}<span class="grow"></span>${probs}<span>${pos}</span>`
  $('#outp')?.querySelector('.progress')?.remove()
  if (S.running) $('#outp')?.insertAdjacentHTML('afterbegin', '<div class="progress"></div>')
}

// ---------- actions ----------

async function act(a: string, el?: HTMLElement) {
  const d = cur()
  // Actions from context menus and the Window menu carry an argument after a colon.
  const [verb, arg] = a.includes(':') ? [a.slice(0, a.indexOf(':')), a.slice(a.indexOf(':') + 1)] : [a, '']
  if (arg) {
    const doc = S.docs.find((x) => x.id === +arg)
    const entry = S.folder[+arg]
    switch (verb) {
      case 'tab': return doc && activate(doc.id)
      case 'close-tab': return doc && closeDoc(doc.id)
      case 'close-others': for (const x of S.docs.filter((x) => x.id !== +arg)) { await closeDoc(x.id); if (S.docs.includes(x)) return } return
      case 'reveal-tab': return doc?.path && api.reveal(doc.path)
      case 'open-file': return entry && (entry.kind === 'data' ? setDataFile(entry.path) : entry.kind === 'dir' ? loadFolder(entry.path) : openPath(entry.path))
      case 'use-data': return entry?.kind === 'data' ? setDataFile(entry.path) : toast('Only a data file can be the data file of the input')
      case 'reveal-file': return entry && api.reveal(entry.path)
    }
    return
  }
  switch (a) {
    case 'new': return newDoc()
    case 'open': { const p = await api.openDialog(); if (p) openPath(p); return }
    case 'save': return void save()
    case 'save-as': return void save(d, true)
    case 'print': return window.print()
    case 'close-tab': return d && closeDoc(d.id)
    case 'close-window': {
      for (const x of [...S.docs]) { if (isDirty(x)) { activate(x.id); await closeDoc(x.id); if (S.docs.includes(x)) return } }
      return api.quit()
    }
    case 'run': return run()
    case 'run-anyway': return run(true)
    case 'stop': return api.stop()
    case 'dismiss': S.bar = null; return renderBar()
    case 'answer-missing': case 'answer-value': {
      if (S.bar?.kind !== 'question' || !d) return
      await api.answer(d.path, S.bar.q.dataFile, S.bar.q.code, a === 'answer-missing')
      S.bar = null
      return run()
    }
    case 'plots': return d?.plots && api.openPlots(d.outPath, S.init.mplus).catch((e) => toast(errText(e)))
    case 'diagram': return d?.out && api.openDiagram(d.outPath, S.init.mplus).catch((e) => toast(errText(e)))
    case 'export': return exportMenu(el ?? $('[data-act=export]'))
    case 'mplus-location': {
      S.init = { ...S.init, ...(await api.chooseMplus()) }
      if (S.init.mplus && S.bar?.kind === 'error') S.bar = null
      return render()
    }
    case 'toggle-files': S.layout.files = !S.layout.files; if (S.layout.files && !S.folderDir && d?.path) loadFolder(dirOf(d.path)); persist(); return render()
    case 'toggle-vars': S.layout.vars = !S.layout.vars; persist(); return render()
    case 'toggle-output': S.layout.output = !S.layout.output; if (!S.layout.output) S.outMax = false; persist(); return render()
    case 'toggle-outmax': if (!d?.out || d.outOnly) return; S.outMax = !S.outMax; render(); renderOutHead(); return S.outMax ? output.focus() : editor.focus()
    case 'toggle-outline': S.layout.outlineHidden = !S.layout.outlineHidden; persist(); return renderOutline()
    case 'find': return openSearchPanel(lastView())
    case 'replace': return openSearchPanel(editor)
    case 'goto': return gotoLine(editor)
    case 'comment': return toggleComment(editor)
    case 'next-problem': editor.focus(); return nextDiagnostic(editor)
    case 'find-next': return findNext(lastView())
    case 'find-prev': return findPrevious(lastView())
    case 'select-all': {
      const ae = document.activeElement as HTMLInputElement | null
      if (ae && /^(INPUT|TEXTAREA)$/.test(ae.tagName)) return ae.select()
      const v = lastView(); v.focus(); return selectAll(v)
    }
    case 'diagrammer': return api.openDiagram('', S.init.mplus).catch((e) => toast(errText(e)))
    case 'shortcuts': return shortcutsDialog()
    case 'report': return api.openURL('https://github.com/ArneBouten/ninety/issues')
    case 'undo': return undo(editor)
    case 'redo': return redo(editor)
    case 'zoom-in': return zoom(1)
    case 'zoom-out': return zoom(-1)
    case 'zoom-reset': return zoom(0)
    case 'next-tab': case 'prev-tab': {
      if (S.docs.length < 2) return
      const i = S.docs.findIndex((x) => x.id === S.active)
      return activate(S.docs[(i + (a === 'next-tab' ? 1 : -1) + S.docs.length) % S.docs.length].id)
    }
    case 'choose-data': {
      if (!d?.path) return
      const p = await api.dataDialog(dirOf(d.path))
      if (p) setDataFile(p)
      return
    }
    case 'lavaan': return lavaanDialog()
    case 'lavaan-convert': return convertPasted()
    case 'help-guide': return api.openURL('https://www.statmodel.com/ugexcerpts.shtml')
    case 'help-forum': return api.openURL('https://www.statmodel.com/discussion/')
    case 'help-mplus': return api.openURL('https://www.statmodel.com/orderonline/')
    case 'about': return ask('Ninety for Mplus', `Version ${S.init.version}. Free and open source (MIT), by Arne Bouten. An independent project, not made, endorsed or supported by Muthén & Muthén.`, [['ok', 'Close', true]])
  }
}

function setDataFile(path: string) {
  const d = cur()
  if (!d) return
  let ref = path
  if (d.path && path.toLowerCase().startsWith(dirOf(d.path).toLowerCase() + '\\')) ref = path.slice(dirOf(d.path).length + 1)
  if (d.path && path.toLowerCase().startsWith(dirOf(d.path).toLowerCase() + '/')) ref = path.slice(dirOf(d.path).length + 1)
  const text = editor.state.doc.toString()
  const m = text.match(/^([^!\n]*\bFILE\s*(=|IS)\s*)([^;\n]*)/im)
  if (m && m.index !== undefined) {
    const from = m.index + m[1].length
    editor.dispatch({ changes: { from, to: from + m[3].length, insert: ref } })
  } else {
    const title = text.match(/^\s*TITLE\s*:[^\n]*\n?/i)
    const at = title ? (title.index ?? 0) + title[0].length : 0
    editor.dispatch({ changes: { from: at, insert: `DATA: FILE = ${ref};\n` } })
  }
  loadData(d)
}

function exportMenu(anchor: HTMLElement) {
  const d = cur()
  if (!d?.path) return
  closePop()
  const r = anchor.getBoundingClientRect()
  const pop = document.createElement('div')
  pop.className = 'pop'
  pop.style.left = r.left + 'px'
  pop.style.top = r.bottom + 6 + 'px'
  pop.innerHTML = `<button data-x="1"><span>Variables in the model</span><small>Full input, data with only these variables, codebook</small></button>
    <button data-x="0"><span>All variables</span><small>Full input, all data, codebook</small></button>`
  document.body.appendChild(pop)
  pop.querySelectorAll<HTMLElement>('[data-x]').forEach((b) => (b.onclick = async () => {
    closePop()
    if ((isDirty(d) || !d.path) && !(await save(d))) return
    try {
      const dir = await api.exportDoc(d.path, editor.state.doc.toString(), b.dataset.x === '1')
      toast(`Exported to ${base(dir)}`, ['Show', () => api.reveal(dir)])
    } catch (e) { toast(errText(e)) }
  }))
  setTimeout(() => document.addEventListener('mousedown', outside, { once: true }), 0)
  function outside(e: MouseEvent) { if (!pop.contains(e.target as Node)) closePop() }
}
const closePop = () => document.querySelectorAll('.pop').forEach((p) => p.remove())

// ---------- lavaan ----------

let pasteRange: { from: number; to: number } | null = null
async function checkPaste() {
  const sel = editor.state.selection.main
  // The pasted text ends at the cursor; look back over the last change.
  const text = editor.state.doc.toString()
  if (!/=~|~~|~/.test(text)) return
  if (!(await api.looksLavaan(text))) return
  const start = Math.max(0, text.lastIndexOf('\n\n', sel.head - 1))
  pasteRange = { from: start, to: sel.head }
  S.bar = { kind: 'lavaan', ...pasteRange }
  renderBar()
}

async function convertPasted() {
  const doc = editor.state.doc.toString()
  const hasModel = /^\s*MODEL\s*:/im.test(doc.replace(/^([\s\S]*?)$/, '$1'))
  const r = pasteRange ?? { from: 0, to: doc.length }
  const piece = editor.state.sliceDoc(r.from, r.to)
  const conv = await api.lavaan(piece, !hasModel || r.from === 0 && r.to === doc.length)
  editor.dispatch({ changes: { from: r.from, to: r.to, insert: conv.text } })
  S.bar = null
  renderBar()
  if (conv.notes?.length) await ask('Converted from lavaan', '', [['ok', 'OK', true]], `<ul>${conv.notes.map((n) => `<li>${esc(n)}</li>`).join('')}</ul>`)
  editor.focus()
}

async function lavaanDialog() {
  const html = `<textarea id="lv" spellcheck="false" placeholder="f =~ y1 + y2 + y3&#10;f ~ x"></textarea>`
  const r = await ask('Convert a lavaan model', 'Paste the model from R. Ninety writes the Mplus MODEL syntax at the cursor.', [['convert', 'Convert', true], ['cancel', 'Cancel']], html)
  const text = (document.getElementById('lv-last') as HTMLTextAreaElement | null)?.value ?? lastDialogValue
  if (r !== 'convert' || !text.trim()) return editor.focus()
  const hasModel = /^\s*MODEL\s*:/im.test(editor.state.doc.toString())
  const conv = await api.lavaan(text, !hasModel)
  // The model goes on lines of its own, below the line with the cursor.
  const line = editor.state.doc.lineAt(editor.state.selection.main.head)
  const blank = line.text.trim() === ''
  const pos = blank ? line.from : line.to
  const insert = (blank ? '' : '\n') + conv.text.replace(/\n+$/, '')
  editor.dispatch({ changes: { from: pos, to: blank ? line.to : pos, insert }, selection: { anchor: pos + insert.length } })
  if (conv.notes?.length) await ask('Converted from lavaan', '', [['ok', 'OK', true]], `<ul>${conv.notes.map((n) => `<li>${esc(n)}</li>`).join('')}</ul>`)
  editor.focus()
}

// ---------- small UI pieces ----------

let lastDialogValue = ''
function ask(title: string, body: string, buttons: [string, string, boolean?][], extra = ''): Promise<string> {
  return new Promise((resolve) => {
    const dlg = document.createElement('dialog')
    dlg.innerHTML = `<h3>${esc(title)}</h3>${body ? `<p>${esc(body)}</p>` : ''}${extra}<div class="row">${buttons.map(([k, l, p]) => `<button class="btn${p ? ' p' : ''}" data-k="${k}">${esc(l)}</button>`).join('')}</div>`
    document.body.appendChild(dlg)
    dlg.showModal()
    const ta = dlg.querySelector('textarea')
    if (ta) ta.focus()
    dlg.querySelectorAll<HTMLElement>('[data-k]').forEach((b) => (b.onclick = () => { lastDialogValue = ta?.value ?? ''; dlg.close(b.dataset.k) }))
    dlg.addEventListener('close', () => {
      resolve(dlg.returnValue)
      dlg.remove()
      setTimeout(() => { if (!document.querySelector('dialog[open]') && !document.activeElement?.closest('input, textarea, .cm-editor')) editor?.focus() }, 0)
    })
  })
}

function toast(msg: string, action?: [string, () => void]) {
  document.querySelectorAll('.toast').forEach((t) => t.remove())
  const t = document.createElement('div')
  t.className = 'toast'
  t.innerHTML = `<span>${esc(msg)}</span>${action ? `<button>${esc(action[0])}</button>` : ''}`
  if (action) t.querySelector('button')!.onclick = () => { action[1](); t.remove() }
  document.body.appendChild(t)
  setTimeout(() => t.remove(), 5000)
}

function zoom(step: number) {
  S.fontSize = step === 0 ? 13 : Math.min(24, Math.max(10, S.fontSize + step))
  editor.dispatch({ effects: fontC.reconfigure(fontTheme(S.fontSize)) })
  output.dispatch({ effects: fontC.reconfigure(fontTheme(S.fontSize - 0.5)) })
  persist()
}

let persistTimer = 0
function persist() {
  clearTimeout(persistTimer)
  persistTimer = window.setTimeout(() => api.saveLayout(S.layout, S.fontSize), 400)
}

function splitters() {
  document.querySelectorAll<HTMLElement>('[data-split]').forEach((g) => {
    g.onmousedown = (e) => {
      e.preventDefault()
      const kind = g.dataset.split!
      g.classList.add('dragging')
      const startX = e.clientX, startY = e.clientY
      const L = S.layout
      const w0 = kind === 'files' ? L.filesW : L.varsW
      const center = $('.center').getBoundingClientRect()
      const move = (m: MouseEvent) => {
        if (kind === 'files') L.filesW = Math.min(420, Math.max(160, w0 + m.clientX - startX))
        else if (kind === 'vars') L.varsW = Math.min(520, Math.max(200, w0 - (m.clientX - startX)))
        else L.outputPct = Math.min(80, Math.max(15, ((center.bottom - m.clientY) / center.height) * 100))
        renderLayout()
      }
      const up = () => { g.classList.remove('dragging'); document.removeEventListener('mousemove', move); persist(); editor.requestMeasure() }
      document.addEventListener('mousemove', move)
      document.addEventListener('mouseup', up, { once: true })
      void startY
    }
  })
}

// Shortcuts when there is no native menu (design preview, or a platform without one).
function browserKeys() {
  const map: Record<string, string> = { 'Ctrl+n': 'new', 'Ctrl+o': 'open', 'Ctrl+s': 'save', 'Ctrl+Shift+S': 'save-as', 'Ctrl+e': 'export', 'Ctrl+w': 'close-tab', 'Alt+r': 'run', 'Alt+v': 'plots', 'Alt+d': 'diagram', 'Ctrl+j': 'toggle-output', 'Ctrl+Shift+E': 'toggle-files', 'Ctrl+Shift+V': 'toggle-vars', 'Ctrl+Shift+O': 'toggle-outmax', 'F5': 'run', 'F8': 'next-problem' }
  document.addEventListener('keydown', (e) => {
    const k = (e.ctrlKey || e.metaKey ? 'Ctrl+' : '') + (e.shiftKey && (e.ctrlKey || e.metaKey) ? 'Shift+' : '') + (e.altKey ? 'Alt+' : '') + e.key
    const a = map[k]
    if (a) { e.preventDefault(); act(a) }
  })
}

// ---------- start ----------

async function boot() {
  S.native = await connect()
  S.init = await api.init()
  S.fontSize = S.init.fontSize || 13
  if (S.init.layout && S.init.layout.varsW) S.layout = { ...S.layout, ...S.init.layout }
  document.documentElement.style.setProperty('--fs', S.fontSize + 'px')
  const theme = new URLSearchParams(location.search).get('theme') || S.init.theme
  if (theme) document.documentElement.dataset.theme = theme
  shell()
  makeEditors()
  api.on('menu', (a: string) => act(a))
  api.on('open', (p: string) => openPath(p))
  api.on('run:log', (l: string) => { S.runLog = l.length > 60 ? l.slice(0, 60) + '…' : l })
  api.on('run:done', onRunDone)
  // F5 runs too, as in most editors.
  document.addEventListener('keydown', (e) => { if (e.key === 'F5') { e.preventDefault(); act('run') } })
  if (!S.native) browserKeys()
  if (S.init.startFile) await openPath(S.init.startFile)
  render()
  if (S.init.autoRun && cur()) setTimeout(() => run(), 600)
  if (!S.native && new URLSearchParams(location.search).get('second')) openPath(S.init.startFile.replace('cfa', 'sem'))
  if (!S.native && new URLSearchParams(location.search).get('question')) run()
}

boot()
