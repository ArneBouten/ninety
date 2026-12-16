// The bridge to Ninety's Go side. In a plain browser (design preview) a mock stands in.
import type { VarInfo } from './mplus'

export type Layout = { files: boolean; vars: boolean; output: boolean; filesW: number; varsW: number; outputPct: number; outlineHidden?: boolean }
export type Init = { version: string; platform: string; mplus: string; mplusName: string; recent: string[]; startFile: string; fontSize: number; layout: Layout; autoRun?: boolean; theme?: string }
export type Doc = { path: string; text: string; outPath: string; out: string; outTime: number; plots: boolean }
export type Entry = { name: string; path: string; kind: 'inp' | 'out' | 'data' | 'dir' }
export type DataInfo = { path: string; name: string; rows: number; vars: VarInfo[] | null; converted: boolean; notes?: string[]; error?: string }
export type Question = { dataFile: string; code: number; rows: number; vars: string[] }
export type Problem = { level: 'error' | 'warning' | 'note'; line: number; msg: string }
export type RunStart = { started: boolean; questions?: Question[]; problems?: Problem[]; full?: string; error?: string }
export type RunDone = { path: string; outPath: string; out: string; seconds: number; stopped: boolean; error?: string; plots: boolean }

type Bridge = {
  call: (method: string, ...args: unknown[]) => Promise<any>
  on: (event: string, cb: (data: any) => void) => void
}

let bridge: Bridge

export async function connect(): Promise<boolean> {
  try {
    const url = '/wails/runtime.js'
    const rt: any = await import(/* @vite-ignore */ url)
    bridge = {
      call: (m, ...a) => rt.Call.ByName(`main.Service.${m}`, ...a),
      on: (e, cb) => rt.Events.On(e, (ev: any) => cb(ev?.data)),
    }
    return true
  } catch {
    const { mock } = await import('./mock')
    bridge = mock
    return false
  }
}

export const api = {
  init: (): Promise<Init> => bridge.call('Init'),
  setDirty: (d: boolean) => bridge.call('SetDirty', d),
  quit: () => bridge.call('Quit'),
  setTitle: (t: string) => bridge.call('SetTitle', t),
  saveLayout: (l: Layout, fontSize: number) => bridge.call('SaveLayout', l, fontSize),
  openDialog: (): Promise<string> => bridge.call('OpenDialog'),
  saveDialog: (name: string): Promise<string> => bridge.call('SaveDialog', name),
  dataDialog: (dir: string): Promise<string> => bridge.call('DataDialog', dir),
  exists: (p: string): Promise<boolean> => bridge.call('Exists', p),
  setMenuState: (st: Record<string, unknown>) => bridge.call('SetMenuState', st),
  lint: (p: string, text: string): Promise<Problem[] | null> => bridge.call('Lint', p, text),
  readDoc: (p: string): Promise<Doc> => bridge.call('ReadDoc', p),
  saveDoc: (p: string, text: string): Promise<void> => bridge.call('SaveDoc', p, text),
  folder: (dir: string): Promise<Entry[]> => bridge.call('Folder', dir),
  data: (p: string, text: string): Promise<DataInfo | null> => bridge.call('Data', p, text),
  answer: (p: string, file: string, code: number, missing: boolean): Promise<void> => bridge.call('Answer', p, file, code, missing),
  run: (p: string, text: string, mplus: string, force: boolean): Promise<RunStart> => bridge.call('Run', p, text, mplus, force),
  stop: () => bridge.call('Stop'),
  exportDoc: (p: string, text: string, onlyUsed: boolean): Promise<string> => bridge.call('Export', p, text, onlyUsed),
  chooseMplus: (): Promise<Init> => bridge.call('ChooseMplus'),
  openPlots: (out: string, mplus: string) => bridge.call('OpenPlots', out, mplus),
  openDiagram: (out: string, mplus: string) => bridge.call('OpenDiagram', out, mplus),
  openURL: (u: string) => bridge.call('OpenURL', u),
  reveal: (p: string) => bridge.call('Reveal', p),
  lavaan: (text: string, withHeader: boolean): Promise<{ text: string; notes: string[] }> => bridge.call('Lavaan', text, withHeader),
  looksLavaan: (text: string): Promise<boolean> => bridge.call('LooksLavaan', text),
  on: (e: string, cb: (d: any) => void) => bridge.on(e, cb),
}
