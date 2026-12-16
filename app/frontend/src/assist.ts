// Help while writing an input: checks while typing (the same checks as Run) and an
// explanation of whatever the pointer rests on.
import { hoverTooltip, EditorView } from '@codemirror/view'
import type { EditorState } from '@codemirror/state'
import { linter, type Diagnostic } from '@codemirror/lint'
import type { Problem } from './api'
import type { VarInfo } from './mplus'
import { commandHelp, optionHelp, keywordHelp, symbolHelp, sectionAt, guide, type Help } from './help'

const word = /[A-Za-z_][\w.#]*/g

// Ninety wraps long lines itself, so a line over 90 characters is no problem here.
const skip = (msg: string) => /^Line is \d+ characters/.test(msg)

// The part of a line a problem is about: a name from the message when the line holds
// it, otherwise the line without its indentation and comment.
function rangeFor(state: EditorState, p: Problem): { from: number; to: number } | null {
  const doc = state.doc
  const names = [...p.msg.matchAll(word)].map((m) => m[0]).filter((w) => w.length > 0 && /[a-z0-9_]/.test(w) && !/^(is|in|not|the|and|or|of|to|on|at|be|it|a|an|did|you|mean|this|line|by|with|from|has|have|which|can|but)$/i.test(w))
  const find = (from: number, to: number): { from: number; to: number } | null => {
    const text = doc.sliceString(from, to)
    const code = text.split('!')[0]
    for (const n of names) {
      const m = new RegExp(`(^|[^\\w.#])(${n.replace(/[.#]/g, '\\$&')})(?![\\w.#])`, 'i').exec(code)
      if (m) return { from: from + m.index + m[1].length, to: from + m.index + m[1].length + m[2].length }
    }
    return null
  }
  if (p.line > 0 && p.line <= doc.lines) {
    const line = doc.line(p.line)
    const hit = find(line.from, line.to)
    if (hit) return hit
    const code = line.text.split('!')[0]
    const start = code.length - code.trimStart().length
    const end = code.trimEnd().length
    return end > start ? { from: line.from + start, to: line.from + end } : { from: line.from, to: line.to }
  }
  // A problem about the data, such as a text column: mark where the input names it.
  const text = doc.toString()
  const body = text.search(/^\s*(VARIABLE|DEFINE|ANALYSIS|MODEL)\s*:/im)
  if (body >= 0) {
    const hit = find(body, doc.length)
    if (hit) return hit
  }
  const data = text.search(/\bFILE\s*(=|IS)/i)
  if (data >= 0) {
    const line = doc.lineAt(data)
    return { from: line.from, to: line.to }
  }
  return null
}

export function mplusLinter(lint: (text: string) => Promise<Problem[] | null>) {
  return linter(async (view) => {
    const text = view.state.doc.toString()
    if (!text.trim()) return []
    const ps = await lint(text)
    if (!ps || view.state.doc.toString() !== text) return []
    const out: Diagnostic[] = []
    for (const p of ps) {
      if (skip(p.msg)) continue
      const r = rangeFor(view.state, p)
      if (!r) continue
      const d: Diagnostic = { ...r, severity: p.level === 'error' ? 'error' : 'warning', message: p.msg }
      const fix = p.msg.match(/Did you mean ([\w.#]+)\?/)
      if (fix) d.actions = [{ name: `Use ${fix[1]}`, apply: (v, from, to) => v.dispatch({ changes: { from, to, insert: fix[1] } }) }]
      out.push(d)
    }
    return out
  }, { delay: 600 })
}

// ---- hover help ----

function card(title: string, text: string, foot = '') {
  const dom = document.createElement('div')
  dom.className = 'cm-help'
  dom.innerHTML = `<b></b><p></p>${foot ? '<small></small>' : ''}`
  dom.querySelector('b')!.textContent = title
  dom.querySelector('p')!.textContent = text
  if (foot) dom.querySelector('small')!.textContent = foot
  return dom
}

function helpCard(title: string, h: Help) { return card(title, h.text, guide(h)) }

function varCard(v: VarInfo) {
  const lines: string[] = []
  if (v.label) lines.push(v.label)
  if (v.original) lines.push(`In the data file: ${v.original}`)
  const vl = (v.valueLabels ?? []).slice().sort((a, b) => a.Value - b.Value)
  if (vl.length) lines.push(vl.slice(0, 6).map((l) => `${l.Value} = ${l.Label}`).join(', ') + (vl.length > 6 ? ', …' : ''))
  if (v.missing) lines.push(`Missing in the data file: ${v.missing}`)
  if (v.text) lines.push('Holds text, so Mplus can’t use it.')
  return card(v.name, lines.join('\n') || 'A variable in the data file.')
}

export function mplusHover(getVars: () => VarInfo[]) {
  return hoverTooltip((view, pos, side) => {
    const line = view.state.doc.lineAt(pos)
    const col = pos - line.from
    const before = line.text.slice(0, col)
    if (before.includes('!')) return null
    const sec = sectionAt(view.state.doc.sliceString(0, line.from) + before)
    if (sec === 'TITLE' && !/^\s*TITLE\s*:/i.test(line.text)) return null

    // Symbols: @ * | [ $
    const ch = line.text[side < 0 ? col - 1 : col] ?? ''
    if (sec.startsWith('MODEL') && symbolHelp[ch]) {
      const at = side < 0 ? pos - 1 : pos
      return { pos: at, end: at + 1, above: true, create: () => ({ dom: card(ch === '[' ? '[ ]' : ch, symbolHelp[ch]) }) }
    }

    // The word under the pointer.
    let m: RegExpExecArray | null
    const re = new RegExp(word.source, 'g')
    while ((m = re.exec(line.text))) {
      if (m.index <= col && col <= m.index + m[0].length) break
    }
    if (!m || m.index > col || col > m.index + m[0].length) return null
    const w = m[0], W = w.toUpperCase()
    const from = line.from + m.index, to = from + w.length
    const at = (dom: HTMLElement) => ({ pos: from, end: to, above: true, create: () => ({ dom }) })
    const rest = line.text.slice(m.index + w.length)

    // A command header, such as ANALYSIS: or MODEL INDIRECT:
    const head = line.text.match(/^\s*([A-Za-z]+(?:[ \t]+[A-Za-z]+)?)\s*:/)
    if (head && m.index < head[0].length) {
      const name = sectionAt(head[0])
      if (commandHelp[name]) return at(helpCard(name, commandHelp[name]))
    }
    const opts = optionHelp[sec.split(' ')[0]] ?? {}
    // An option, such as ESTIMATOR in ESTIMATOR = MLR, or an OUTPUT keyword such as STDYX.
    if (opts[W] && (/^\s*(=|IS\b|ARE\b)/i.test(rest) || sec === 'OUTPUT')) return at(helpCard(W, opts[W]))
    // A value, such as MLR in ESTIMATOR = MLR.
    const stmt = view.state.doc.sliceString(Math.max(0, from - 400), from)
    const opt = stmt.slice(stmt.lastIndexOf(';') + 1).match(/(\w+)\s*(?:=|\bIS\b|\bARE\b)[^=]*$/i)
    if (opt) {
      const o = opts[opt[1].toUpperCase()]
      const v = o?.values?.[W]
      if (v) return at(card(`${opt[1].toUpperCase()} = ${W}`, v, guide(o!)))
    }
    if (sec.startsWith('MODEL') && keywordHelp[W]) return at(helpCard(W, keywordHelp[W]))
    // A variable from the data file.
    const v = getVars().find((x) => x.name.toUpperCase() === W || x.original?.toUpperCase() === W)
    if (v) return at(varCard(v))
    return null
  }, { hoverTime: 350 })
}

export const assistTheme = EditorView.theme({
  '.cm-tooltip.cm-tooltip-hover, .cm-tooltip.cm-tooltip-lint': { background: 'var(--panel)', color: 'var(--ink)', border: '1px solid var(--frame)', borderRadius: '6px', boxShadow: 'var(--shadow)' },
  '.cm-help': { padding: '8px 11px', maxWidth: '340px', fontFamily: 'var(--ui)', fontSize: '12.5px', lineHeight: '1.45' },
  '.cm-help b': { display: 'block', fontFamily: 'var(--mono)', fontSize: '12px', marginBottom: '3px' },
  '.cm-help p': { margin: 0, whiteSpace: 'pre-line' },
  '.cm-help small': { display: 'block', marginTop: '5px', color: 'var(--faint)', fontSize: '11.5px' },
  '.cm-diagnostic': { fontFamily: 'var(--ui)', fontSize: '12.5px', padding: '6px 10px', maxWidth: '380px' },
  '.cm-diagnostic-error': { borderLeft: '3px solid var(--err)' },
  '.cm-diagnostic-warning': { borderLeft: '3px solid var(--amber)' },
  '.cm-diagnosticAction': { font: 'inherit', fontWeight: '600', background: 'var(--accent-strong)', color: '#fff', border: 0, borderRadius: '4px', padding: '2px 8px', marginLeft: '8px', display: 'inline-block' },
})
