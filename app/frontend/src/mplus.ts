// Mplus syntax for CodeMirror: commands, keywords, comments, numbers and parameter marks.
import { StreamLanguage, HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { tags as t } from '@lezer/highlight'
import type { CompletionContext, CompletionResult, Completion } from '@codemirror/autocomplete'
import { commandHelp, optionHelp } from './help'

export const commands = ['TITLE', 'DATA', 'VARIABLE', 'DEFINE', 'ANALYSIS', 'MODEL', 'OUTPUT', 'SAVEDATA', 'PLOT', 'MONTECARLO',
  'MODEL INDIRECT', 'MODEL CONSTRAINT', 'MODEL TEST', 'MODEL PRIORS', 'MODEL POPULATION', 'MODEL MISSING',
  'DATA IMPUTATION', 'DATA WIDETOLONG', 'DATA LONGTOWIDE', 'DATA TWOPART', 'DATA MISSING', 'DATA SURVIVAL', 'DATA COHORT']

const keywords = new Set(['BY', 'ON', 'WITH', 'PON', 'PWITH', 'XWITH', 'IS', 'ARE', 'ALL', 'IND', 'VIA', 'MOD', 'AT', 'DO', 'IF', 'THEN', 'ELSE', 'AND', 'OR', 'NOT', 'EQ', 'NE', 'GT', 'LT', 'GE', 'LE', 'NEW'])

const options: Record<string, string[]> = {
  DATA: ['FILE', 'FORMAT', 'TYPE', 'NOBSERVATIONS', 'NGROUPS', 'LISTWISE', 'SWMATRIX', 'VARIANCES'],
  VARIABLE: ['NAMES', 'USEVARIABLES', 'USEOBSERVATIONS', 'MISSING', 'CATEGORICAL', 'NOMINAL', 'COUNT', 'CENSORED', 'GROUPING', 'IDVARIABLE', 'CLUSTER', 'WITHIN', 'BETWEEN', 'WEIGHT', 'STRATIFICATION', 'AUXILIARY', 'CLASSES', 'KNOWNCLASS', 'TSCORES', 'TINTERVAL', 'LAGGED', 'SURVIVAL', 'TIMECENSORED', 'CONSTRAINT', 'SUBPOPULATION', 'CENTERING', 'DSURVIVAL', 'FREQWEIGHT', 'BWEIGHT', 'WTSCALE', 'BWTSCALE', 'REPWEIGHTS', 'FINITE', 'PATTERN'],
  ANALYSIS: ['TYPE', 'ESTIMATOR', 'PARAMETERIZATION', 'LINK', 'ALGORITHM', 'INTEGRATION', 'STARTS', 'STITERATIONS', 'PROCESSORS', 'BOOTSTRAP', 'ROTATION', 'ITERATIONS', 'CONVERGENCE', 'MODEL', 'CHAINS', 'BITERATIONS', 'FBITERATIONS', 'POINT', 'THIN', 'DISTRIBUTION', 'LRTSTARTS', 'H1ITERATIONS', 'COVERAGE', 'ADDFREQUENCY', 'MITERATIONS', 'MCONVERGENCE', 'LOGHIGH', 'LOGLOW', 'UCELLSIZE', 'ESTBASELINE'],
  OUTPUT: ['SAMPSTAT', 'STANDARDIZED', 'STDYX', 'STDY', 'STD', 'MODINDICES', 'RESIDUAL', 'CINTERVAL', 'TECH1', 'TECH4', 'TECH8', 'TECH10', 'TECH11', 'TECH14', 'SVALUES', 'PATTERNS', 'FSDETERMINACY', 'NOCHISQUARE', 'H1SE', 'LOGRANK', 'ALIGNMENT', 'ENTROPY'],
  SAVEDATA: ['FILE', 'SAVE', 'FORMAT', 'MISSFLAG', 'RESULTS', 'ESTIMATES', 'TECH3', 'TECH4', 'BPARAMETERS', 'RECORDLENGTH', 'SAMPLE', 'COVARIANCE', 'FACTORS'],
  PLOT: ['TYPE', 'SERIES', 'FACTORS', 'MONITOR'],
}
const values: Record<string, string[]> = {
  ESTIMATOR: ['ML', 'MLR', 'MLM', 'MLMV', 'MLF', 'WLS', 'WLSM', 'WLSMV', 'ULS', 'ULSMV', 'BAYES', 'GLS'],
  TYPE: ['GENERAL', 'MIXTURE', 'TWOLEVEL', 'THREELEVEL', 'CROSSCLASSIFIED', 'COMPLEX', 'RANDOM', 'EFA', 'BASIC', 'MISSING', 'IMPUTATION', 'MONTECARLO', 'PLOT1', 'PLOT2', 'PLOT3'],
}

export const allOptions = Array.from(new Set(Object.values(options).flat()))

type St = { block: boolean; cmd: string }

const lang = StreamLanguage.define<St>({
  name: 'mplus',
  startState: () => ({ block: false, cmd: '' }),
  copyState: (s) => ({ ...s }),
  token(stream, st) {
    if (st.block) {
      if (stream.skipTo('*!')) { stream.match('*!'); st.block = false } else stream.skipToEnd()
      return 'comment'
    }
    if (stream.match('!*')) { st.block = true; return 'comment' }
    if (stream.peek() === '!') { stream.skipToEnd(); return 'comment' }
    if (stream.eatSpace()) return null
    if (stream.sol() || stream.string.slice(0, stream.pos).trim() === '') {
      const m = stream.match(/^([A-Za-z]+(?:\s+[A-Za-z]+)?)\s*:/, false) as RegExpMatchArray | null
      if (m) {
        const name = m[1].toUpperCase().replace(/\s+/, ' ')
        const hit = commands.find((c) => c === name || (c.startsWith(name) && name.length >= 4) || (name.startsWith(c.split(' ')[0]) && c.split(' ')[0].length >= 4 && !name.includes(' ')))
        if (hit || /^MODEL\s+\w+$/i.test(m[1])) {
          stream.match(/^[A-Za-z]+(?:\s+[A-Za-z]+)?\s*:/)
          st.cmd = (hit ?? 'MODEL').split(' ')[0]
          return 'heading'
        }
      }
    }
    if (st.cmd === 'TITLE') { stream.skipTo(';') ? stream.next() : stream.skipToEnd(); return 'string' }
    if (stream.match(/^-?\d+(\.\d+)?([eE][-+]?\d+)?/)) return 'number'
    if (stream.match(/^[@*]/)) return 'operator'
    if (stream.match(/^\$\d+/)) return 'operator'
    if (stream.match(/^[[\]()|;=]/)) return 'punctuation'
    if (stream.match(/^%[^%]*%/)) return 'meta'
    const w = stream.match(/^[A-Za-z_][\w.#]*/) as RegExpMatchArray | null
    if (w) {
      const u = w[0].toUpperCase()
      if (keywords.has(u)) return 'keyword'
      if (stream.match(/^\s*(=|IS\b|ARE\b)/i, false) && (options[st.cmd] ?? allOptions).includes(u)) return 'propertyName'
      return 'variableName'
    }
    stream.next()
    return null
  },
  languageData: { commentTokens: { line: '!' } },
})

export const mplusHighlight = HighlightStyle.define([
  { tag: t.heading, color: 'var(--syn-cmd)', fontWeight: '650' },
  { tag: t.keyword, color: 'var(--syn-kw)', fontWeight: '600' },
  { tag: t.propertyName, color: 'var(--syn-opt)', fontWeight: '550' },
  { tag: t.comment, color: 'var(--syn-com)', fontStyle: 'italic' },
  { tag: t.number, color: 'var(--syn-num)' },
  { tag: t.operator, color: 'var(--syn-op)', fontWeight: '600' },
  { tag: t.string, color: 'var(--syn-title)' },
  { tag: t.meta, color: 'var(--syn-kw)', fontWeight: '600' },
  { tag: t.punctuation, color: 'var(--syn-punct)' },
])

export const mplus = [lang, syntaxHighlighting(mplusHighlight)]

export type VarInfo = { name: string; original?: string; label?: string; text?: boolean; used?: boolean; valueLabels?: { Value: number; Label: string }[]; missing?: string }

// Completion: variables from the data file with their labels, then commands, options and values.
export function completions(getVars: () => VarInfo[]) {
  return (ctx: CompletionContext): CompletionResult | null => {
    const word = ctx.matchBefore(/[A-Za-z_][\w.]*/)
    if (!word && !ctx.explicit) return null
    const line = ctx.state.doc.lineAt(ctx.pos)
    const before = line.text.slice(0, ctx.pos - line.from)
    if (before.includes('!')) return null
    const from = word ? word.from : ctx.pos
    const atStart = before.slice(0, from - line.from).trim() === ''
    const vars: Completion[] = getVars().filter((v) => !v.text).map((v) => ({
      label: v.name, type: 'variable', detail: v.label ?? '', boost: v.used ? 2 : 1,
    }))
    const opt = before.match(/(\w+)\s*(=|IS|ARE)\s*[\w\s]*$/i)
    let extra: Completion[] = []
    if (opt && values[opt[1].toUpperCase()]) extra = values[opt[1].toUpperCase()].map((v) => ({ label: v, type: 'enum', boost: 3, info: valueInfo(opt[1].toUpperCase(), v) }))
    else if (atStart) extra = [
      ...commands.map((c) => ({ label: c + ':', type: 'keyword', boost: 0, info: commandHelp[c]?.text })),
      ...allOptions.map((o) => ({ label: o, type: 'property', apply: o + ' = ', boost: -1, info: optionInfo(o) })),
    ]
    else extra = ['BY', 'ON', 'WITH', 'PON', 'PWITH', 'XWITH'].map((k) => ({ label: k, type: 'keyword', boost: -2 }))
    return { from, options: [...extra, ...vars], validFor: /^[\w.]*$/ }
  }
}

// The explanations from the hover help, shown next to the suggestions.
function optionInfo(o: string): string | undefined {
  for (const sec of Object.values(optionHelp)) if (sec[o]) return sec[o].text
}
function valueInfo(o: string, v: string): string | undefined {
  for (const sec of Object.values(optionHelp)) if (sec[o]?.values?.[v]) return sec[o].values![v]
}

// ---- output ----

type OutSt = { inInput: boolean }
const outLang = StreamLanguage.define<OutSt>({
  name: 'mplus-out',
  startState: () => ({ inInput: false }),
  token(stream) {
    const s = stream.string
    if (stream.sol()) {
      if (/^\s*\*\*\* ERROR/.test(s) || /^\s*THE (MODEL ESTIMATION|STANDARD ERRORS).*(NOT|DID NOT|MAY NOT)/.test(s)) { stream.skipToEnd(); return 'invalid' }
      if (/^\s*\*\*\* WARNING/.test(s) || /^\s*WARNING:/.test(s)) { stream.skipToEnd(); return 'annotation' }
      if (/TERMINATED NORMALLY/.test(s)) { stream.skipToEnd(); return 'atom' }
      if (/^[A-Z][A-Z0-9 ,/()\-'.]{3,}$/.test(s.trim()) && !/^[A-Z0-9]+$/.test(s.trim()) && s.trim().split(/\s+/).length >= 2 && s.length - s.trimStart().length <= 1) { stream.skipToEnd(); return 'heading' }
    }
    stream.skipToEnd()
    return null
  },
})

export const outHighlight = HighlightStyle.define([
  { tag: t.heading, color: 'var(--syn-cmd)', fontWeight: '650' },
  { tag: t.invalid, color: 'var(--err)', fontWeight: '600' },
  { tag: t.annotation, color: 'var(--warn)', fontWeight: '600' },
  { tag: t.atom, color: 'var(--ok)' },
])

export const mplusOut = [outLang, syntaxHighlighting(outHighlight)]

export type Section = { key: string; label: string; line: number; tone?: 'err' | 'warn' }

// sections finds the places worth jumping to in an output.
export function sections(out: string): Section[] {
  const lines = out.split('\n')
  const want: [string, RegExp][] = [
    ['Input', /^INPUT INSTRUCTIONS/],
    ['Summary', /^SUMMARY OF ANALYSIS/],
    ['Fit', /^MODEL FIT INFORMATION/],
    ['Results', /^MODEL RESULTS/],
    ['Standardized', /^STANDARDIZED MODEL RESULTS/],
  ]
  const res: Section[] = []
  for (const [label, re] of want) {
    const i = lines.findIndex((l) => re.test(l.trim()))
    if (i >= 0) res.push({ key: label, label, line: i + 1 })
  }
  const err = lines.findIndex((l) => /^\s*\*\*\* ERROR/.test(l) || /THE MODEL ESTIMATION DID NOT TERMINATE NORMALLY/.test(l))
  if (err >= 0) res.unshift({ key: 'err', label: 'Error', line: err + 1, tone: 'err' })
  else {
    const n = lines.filter((l) => /^\s*\*\*\* WARNING/.test(l)).length
    const w = lines.findIndex((l) => /^\s*\*\*\* WARNING/.test(l))
    if (w >= 0) res.unshift({ key: 'warn', label: n > 1 ? `${n} warnings` : 'Warning', line: w + 1, tone: 'warn' })
  }
  return res
}
