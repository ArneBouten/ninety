// Stand-in for the Go side when the interface runs in a plain browser (design preview).
// The output below is from a real Mplus 9.1.1 run on simulated data.

const input = `TITLE: Need frustration in PE, three-factor CFA
DATA: FILE = bpnf_wave1.sav;

ANALYSIS: ESTIMATOR = MLR;

MODEL: autfrus BY autf1-autf4;
  comfrus BY comf1-comf4;
  relfrus BY relf1-relf4;
  ! Items from the need frustration scale, Spanish PE version, wave 1 collected October 2026 in 24 classes

OUTPUT: STDYX;
`

const out = `Mplus VERSION 9.1.1
MUTHEN & MUTHEN
12/16/2026  10:27 AM

INPUT INSTRUCTIONS

  TITLE: Need frustration in PE, three-factor CFA
  DATA: FILE = .ninety\\bpnf_wave1.dat;
  VARIABLE:
    NAMES = id class sex age autf1 autf2 autf3 autf4 comf1 comf2 comf3 comf4 relf1 relf2
       relf3 relf4 tchsupp;
    MISSING = .;
    USEVARIABLES = autf1-relf4;
  ANALYSIS: ESTIMATOR = MLR;
  MODEL: autfrus BY autf1-autf4;
    comfrus BY comf1-comf4;
    relfrus BY relf1-relf4;
    ! Items from the need frustration scale, Spanish PE version, wave 1 collected October
    ! 2026 in 24 classes
  OUTPUT: STDYX;

INPUT READING TERMINATED NORMALLY



Need frustration in PE, three-factor CFA

SUMMARY OF ANALYSIS

Number of groups                                                 1
Number of observations                                         412

Number of dependent variables                                   12
Number of independent variables                                  0
Number of continuous latent variables                            3

Observed dependent variables

  Continuous
   AUTF1       AUTF2       AUTF3       AUTF4       COMF1       COMF2
   COMF3       COMF4       RELF1       RELF2       RELF3       RELF4

Continuous latent variables
   AUTFRUS     COMFRUS     RELFRUS


Estimator                                                      MLR
Information matrix                                        OBSERVED
Maximum number of iterations                                  1000
Convergence criterion                                    0.500D-04

Input data file(s)
  .ninety\\bpnf_wave1.dat

Input data format  FREE


THE MODEL ESTIMATION TERMINATED NORMALLY



MODEL FIT INFORMATION

Number of Free Parameters                       39

Loglikelihood

          H0 Value                       -7658.235
          H0 Scaling Correction Factor      0.9776
            for MLR
          H1 Value                       -7634.593
          H1 Scaling Correction Factor      0.9748
            for MLR

Information Criteria

          Akaike (AIC)                   15394.471
          Bayesian (BIC)                 15551.290
          Sample-Size Adjusted BIC       15427.535
            (n* = (n + 2) / 24)

Chi-Square Test of Model Fit

          Value                             48.610*
          Degrees of Freedom                    51
          P-Value                           0.5691
          Scaling Correction Factor         0.9727
            for MLR

RMSEA (Root Mean Square Error Of Approximation)

          Estimate                           0.000
          90 Percent C.I.                    0.000  0.029
          Probability RMSEA <= .05           1.000

CFI/TLI

          CFI                                1.000
          TLI                                1.000

SRMR (Standardized Root Mean Square Residual)

          Value                              0.025



MODEL RESULTS

                                                    Two-Tailed
                    Estimate       S.E.  Est./S.E.    P-Value

 AUTFRUS  BY
    AUTF1              1.000      0.000    999.000    999.000
    AUTF2              0.960      0.092     10.404      0.000
    AUTF3              0.787      0.074     10.565      0.000
    AUTF4              0.800      0.076     10.573      0.000

 COMFRUS  BY
    COMF1              1.000      0.000    999.000    999.000
    COMF2              1.117      0.106     10.580      0.000
    COMF3              0.948      0.095      9.959      0.000
    COMF4              0.823      0.089      9.238      0.000

 RELFRUS  BY
    RELF1              1.000      0.000    999.000    999.000
    RELF2              0.910      0.075     12.195      0.000
    RELF3              0.769      0.069     11.075      0.000
    RELF4              0.770      0.077     10.064      0.000

 COMFRUS  WITH
    AUTFRUS            0.485      0.062      7.789      0.000

 RELFRUS  WITH
    AUTFRUS            0.398      0.074      5.397      0.000
    COMFRUS            0.478      0.064      7.430      0.000


STANDARDIZED MODEL RESULTS


STDYX Standardization

                                                    Two-Tailed
                    Estimate       S.E.  Est./S.E.    P-Value

 AUTFRUS  BY
    AUTF1              0.744      0.032     23.250      0.000
    AUTF2              0.678      0.037     18.324      0.000
    AUTF3              0.623      0.041     15.195      0.000
    AUTF4              0.588      0.043     13.674      0.000
`

const vars = [
  ['id', 'Participant ID'], ['class', 'Class (24 classes)'], ['sex', 'Sex (0 = boy, 1 = girl)'], ['age', 'Age in years'],
  ['autf1', 'Autonomy frustration 1', 1], ['autf2', 'Autonomy frustration 2', 1], ['autf3', 'Autonomy frustration 3', 1], ['autf4', 'Autonomy frustration 4', 1],
  ['comf1', 'Competence frustration 1', 1], ['comf2', 'Competence frustration 2', 1], ['comf3', 'Competence frustration 3', 1], ['comf4', 'Competence frustration 4', 1],
  ['relf1', 'Relatedness frustration 1', 1], ['relf2', 'Relatedness frustration 2', 1], ['relf3', 'Relatedness frustration 3', 1], ['relf4', 'Relatedness frustration 4', 1],
  ['tchsupp', 'Perceived teacher support', 0, 'teacher_support'],
].map(([name, label, used, original]) => ({ name, label, used: !!used, original, valueLabels: String(name).match(/f\d$/) ? [{ Value: 1, Label: 'Not at all true' }, { Value: 7, Label: 'Completely true' }] : undefined }))
  .concat([{ name: 'school', label: 'School name', used: false, original: undefined, valueLabels: undefined, text: true } as any])

const q = new URLSearchParams(location.search)
const handlers: Record<string, ((d: any) => void)[]> = {}
const emit = (e: string, d: any) => (handlers[e] ?? []).forEach((cb) => cb(d))

export const mock = {
  on: (e: string, cb: (d: any) => void) => { (handlers[e] ??= []).push(cb) },
  async call(m: string, ...a: any[]): Promise<any> {
    switch (m) {
      case 'Init': return {
        version: 'preview', platform: 'windows', mplus: q.get('nomplus') ? '' : 'C:\\Program Files\\Mplus\\Mplus.exe', mplusName: q.get('nomplus') ? '' : 'Mplus 9.1.1',
        recent: ['C:\\Users\\ArneB\\Research\\BPNF\\Wave 1\\bpnf_cfa.inp', 'C:\\Users\\ArneB\\Research\\BPNF\\Wave 1\\bpnf_sem.inp', 'C:\\Users\\ArneB\\Research\\Teachers\\mlm_climate.inp'],
        startFile: q.get('empty') ? '' : 'C:\\Users\\ArneB\\Research\\BPNF\\Wave 1\\bpnf_cfa.inp', fontSize: 13,
        layout: { files: !!q.get('files'), vars: true, output: true, filesW: 220, varsW: 290, outputPct: 46 },
      }
      case 'ReadDoc': return {
        path: a[0], text: a[0].endsWith('sem.inp') ? input.replace('three-factor CFA', 'structural model').replace('OUTPUT', 'MODEL: autfrus-relfrus ON sex tchsupp;\nOUTPUT') : input,
        outPath: a[0].replace(/\.inp$/, '.out'), out: q.get('noout') ? '' : q.get('err') ? out.replace('INPUT READING TERMINATED NORMALLY', '*** ERROR in MODEL command\n  Unknown variable(s) in a BY statement:  AUTF5\n\nINPUT READING TERMINATED NORMALLY') : out,
        outTime: Date.now() - 600000, plots: false,
      }
      case 'Lint': return /\bON\s+agee\b/i.test(a[1]) ? [{ level: 'error', line: a[1].split('\n').findIndex((l: string) => /agee/.test(l)) + 1, msg: 'agee is not in NAMES. Did you mean age?' }] : []
      case 'Exists': return !/only/.test(a[0])
      case 'Folder': return [
        { name: 'bpnf_cfa.inp', path: '', kind: 'inp' }, { name: 'bpnf_sem.inp', path: '', kind: 'inp' },
        { name: 'bpnf_cfa.out', path: '', kind: 'out' }, { name: 'bpnf_wave1.sav', path: '', kind: 'data' },
      ].map((e) => ({ ...e, path: 'C:\\Users\\ArneB\\Research\\BPNF\\Wave 1\\' + e.name }))
      case 'Data': return /FILE\s*=\s*\S/i.test(a[1]) ? { path: 'bpnf_wave1.sav', name: 'bpnf_wave1.sav', rows: 412, vars, converted: true, notes: [] } : null
      case 'Run':
        if (q.get('question')) return { started: false, questions: [{ dataFile: 'bpnf_wave1.sav', code: -999, rows: 9, vars: ['age', 'tchsupp'] }] }
        setTimeout(() => emit('run:log', 'Iteration 12'), 600)
        setTimeout(() => emit('run:done', { path: a[0], outPath: '', out, seconds: 2.4, stopped: false, plots: false }), 1800)
        return { started: true }
      case 'Lavaan': return { text: 'MODEL:\n  f BY y1 y2 y3;\n', notes: [] }
      case 'LooksLavaan': return /=~|~~/.test(a[0])
      default: return null
    }
  },
}
