// The outline of an Mplus output: its headings, with a short explanation of each.

export type Item = { line: number; label: string; level: 1 | 2; tip: string; tone?: 'err' | 'warn' }

// Explanations, at most two sentences. The first pattern that matches wins.
const tips: [RegExp, string][] = [
  [/^INPUT INSTRUCTIONS/, 'Your input as Mplus read it. Ninety ran the full version, with NAMES, USEVARIABLES and MISSING filled in.'],
  [/^SUMMARY OF ANALYSIS/, 'What Mplus analyzed: the number of observations, the variables in the model and the estimator. Check here that the sample size and the variables are what you expect.'],
  [/^SUMMARY OF DATA/, 'Information on the data, such as the number of missing data patterns, or the cluster sizes and intraclass correlations in multilevel data.'],
  [/^SUMMARY OF MISSING DATA PATTERNS/, 'Which combinations of missing values occur in the data, and how often.'],
  [/^COVARIANCE COVERAGE/, 'The proportion of cases with data on each pair of variables. A low value means the covariance of that pair rests on few cases.'],
  [/^UNIVARIATE SAMPLE STATISTICS/, 'Mean, variance, skewness and kurtosis of each variable, and the share of cases at its lowest and highest value. Large shares at the floor or ceiling point to non-normal data.'],
  [/^UNIVARIATE PROPORTIONS AND COUNTS/, 'How many cases fall in each category of each categorical variable. Categories with very few cases can cause estimation problems.'],
  [/^COUNT PROPORTION OF ZERO/, 'The share of zeros and of the lowest and highest values of each count variable.'],
  [/^SUMMARY OF CENSORED LIMITS/, 'The share of cases at the lower and upper limit of each censored variable.'],
  [/^SAMPLE STATISTICS FOR ESTIMATED FACTOR SCORES/, 'Means, covariances and correlations of the factor scores Mplus saved.'],
  [/^SAMPLE STATISTICS/, 'Means, covariances and correlations computed from the data, before the model is estimated.'],
  [/^RANDOM STARTS RESULTS/, 'The loglikelihood of each set of starting values, best first. The best value should appear more than once; otherwise the solution may be a local maximum.'],
  [/MODEL FIT INFORMATION/, 'How well the model reproduces the data. Which indices appear depends on the estimator and the type of model.'],
  [/^Chi-Square Test of Model Fit for the Baseline/, 'The fit of a model in which all variables are unrelated. CFI and TLI compare your model with this one.'],
  [/^Chi-Square Test of Model Fit/, 'Tests whether the model fits the data exactly. In large samples it is almost always significant, so look at the other indices too.'],
  [/^RMSEA/, 'The misfit per degree of freedom, with a confidence interval; values close to 0 mean good fit. Hu and Bentler (1999) proposed .06, for maximum likelihood with continuous data.'],
  [/^CFI\/TLI/, 'How much better the model fits than the baseline model, on a scale up to 1. Hu and Bentler (1999) proposed .95, for maximum likelihood with continuous data.'],
  [/^SRMR/, 'The average difference between the observed and the model-implied correlations. Hu and Bentler (1999) proposed .08.'],
  [/^WRMR/, 'A residual-based fit index for categorical outcomes. It is still experimental, and Muthén advises against relying on it.'],
  [/^Information Criteria/, 'AIC, BIC and sample-size adjusted BIC, for comparing models fitted to the same data. Lower is better; the value on its own means nothing.'],
  [/^Loglikelihood/, 'H0 is the loglikelihood of your model and H1 that of a model with no restrictions. Twice the difference between nested models gives a likelihood ratio test; with MLR, use the scaling correction factors.'],
  [/^Bayesian Posterior Predictive/, 'The posterior predictive p-value compares the fit to the data with the fit to data generated from the model. Values around .50 mean good fit; values close to 0 mean misfit.'],
  [/^MODEL RESULTS/, 'The unstandardized estimates, with their standard error, the estimate divided by its standard error and the two-tailed p-value. Parameters fixed to set the scale have no standard error.'],
  [/STANDARDIZED MODEL RESULTS|^STANDARDIZED SOLUTION/, 'The estimates in standardized form. STDYX standardizes all variables, STDY leaves the covariates in their own units, and STD standardizes only the latent variables.'],
  [/^STDYX Standardization/, 'All variables standardized. Use these for continuous covariates.'],
  [/^STDY Standardization/, 'Outcomes and latent variables standardized, covariates in their own units. Use these for binary covariates, such as gender.'],
  [/^STD Standardization/, 'Only the latent variables standardized; observed variables stay in their own units.'],
  [/R-SQUARE/, 'The proportion of variance in each dependent variable that the model explains. For a factor indicator, this is its reliability.'],
  [/^QUALITY OF NUMERICAL RESULTS/, 'The condition number of the information matrix. A value close to zero points to a model that is not identified, or nearly so.'],
  [/^CONFIDENCE INTERVALS/, 'An interval for each parameter: confidence intervals, or credibility intervals with Bayes.'],
  [/INDIRECT, AND DIRECT EFFECTS/, 'The effects requested in MODEL INDIRECT: each indirect path, their total and the direct effect.'],
  [/MODIFICATION INDICES/, 'How much the chi-square would drop if a fixed parameter were freed, with the expected change (EPC). Free a parameter only when it makes sense in theory.'],
  [/^RESIDUAL OUTPUT/, 'The differences between the observed and the model-estimated means, covariances and correlations. Large residuals show where the model misses the data.'],
  [/^TECHNICAL 1 OUTPUT/, 'The number of each free parameter and its starting value. Error messages refer to these numbers.'],
  [/^TECHNICAL 3 OUTPUT/, 'The covariances and correlations of the parameter estimates.'],
  [/^TECHNICAL 4 OUTPUT/, 'Means, covariances and correlations of the latent variables, as the model estimates them.'],
  [/^TECHNICAL 8 OUTPUT/, 'The progress of the estimation, iteration by iteration. Useful when a model does not converge.'],
  [/^TECHNICAL 9 OUTPUT/, 'Error and warning messages for each replication or imputed data set.'],
  [/^TECHNICAL 10 OUTPUT/, 'Fit for each item, each pair of items and each response pattern of categorical outcomes.'],
  [/^TECHNICAL 11 OUTPUT/, 'The Lo-Mendell-Rubin test of this model against a model with one class less. A small p-value favors the model with more classes.'],
  [/^TECHNICAL 14 OUTPUT/, 'The bootstrapped likelihood ratio test of this model against a model with one class less. A small p-value favors the model with more classes.'],
  [/^TECHNICAL \d+ OUTPUT|^TECHNICAL OUTPUT/, 'Extra output requested with TECH in the OUTPUT command.'],
  [/^FINAL CLASS COUNTS/, 'How many cases belong to each latent class, based on the estimated model or on each case’s most likely class.'],
  [/^CLASSIFICATION QUALITY|^Classification Quality/, 'The entropy, between 0 and 1. Higher values mean the cases are assigned to their classes with more certainty.'],
  [/^Average Latent Class Probabilities/, 'For the cases assigned to each class, their average probability of belonging to every class. High values on the diagonal mean clear classes.'],
  [/^CLASSIFICATION OF INDIVIDUALS/, 'How many cases have each class as their most likely class.'],
  [/^RESULTS IN PROBABILITY SCALE/, 'The probability of each category of the categorical indicators, per latent class.'],
  [/^LATENT CLASS INDICATOR MEANS/, 'The mean or probability of each indicator in each latent class.'],
  [/ODDS RATIO/, 'The same results expressed as odds ratios.'],
  [/^LATENT TRANSITION PROBABILITIES/, 'The probability of moving from each class at one time point to each class at the next.'],
  [/^ALTERNATIVE PARAMETERIZATIONS/, 'The regressions of the latent class variable, with each class in turn as the reference class.'],
  [/^EQUALITY TESTS/, 'Tests of whether the auxiliary variables differ between the latent classes.'],
  [/^C-SPECIFIC CLASSIFICATION/, 'Classification results for each latent class variable separately.'],
  [/^RESULTS FOR EXPLORATORY FACTOR ANALYSIS/, 'The eigenvalues and, for each number of factors, the fit and the rotated loadings.'],
  [/^EXPLORATORY FACTOR ANALYSIS WITH/, 'Fit, rotated loadings and factor correlations for this number of factors.'],
  [/^IRT PARAMETERIZATION/, 'Item discrimination and difficulty, the usual IRT form of the loadings and thresholds.'],
  [/^SAVEDATA INFORMATION/, 'The file Mplus saved and the order of the variables in it.'],
  [/^PLOT INFORMATION/, 'The plots Mplus prepared. They open in the Mplus Editor with the Plot button.'],
  [/^DIAGRAM INFORMATION/, 'The diagram file Mplus wrote. It opens with the Diagram button.'],
  [/^Within Level|^WITHIN LEVEL/, 'Results for the differences within clusters, for example between students in the same class.'],
  [/^Between .*Level|^BETWEEN LEVEL/, 'Results for the differences between clusters, for example between classes.'],
  [/^Latent Class Pattern/, 'Results for this combination of latent classes.'],
  [/^Latent Class/, 'Results for this latent class.'],
  [/^Group /, 'Results for this group.'],
  [/^Categorical Latent Variables/, 'The means of the latent class variable, as logits, and its regressions on covariates.'],
  [/^New\/Additional Parameters/, 'Parameters defined with NEW in MODEL CONSTRAINT, such as an indirect effect.'],
  [/^RESULTS FOR BASIC ANALYSIS/, 'Sample statistics for TYPE = BASIC, without a model. Useful to check the data before modeling.'],
  [/^RESULTS FOR CLASS/, 'Results for this latent class.'],
  [/TRANSITION PROBABILITY ODDS/, 'The transition probabilities expressed as odds and odds ratios.'],
  [/^DESCRIPTIVE STATISTICS FOR DATA MISSING/, 'Descriptive statistics of the variables used to model the missing data.'],
  [/^LOGRANK OUTPUT/, 'The logrank test, comparing the survival curves of the classes or groups.'],
  [/^\*\*\* ERROR/, 'Mplus stopped. The message says what went wrong and, often, on which line of the input.'],
  [/^\*\*\* WARNING/, 'Mplus ran, but something deserves a look. Some warnings are routine, others mean the results can’t be trusted.'],
]

export const tipFor = (heading: string) => tips.find(([re]) => re.test(heading))?.[1] ?? ''

// Lines that look like headings but are not.
const notHeading = /^(MUTHEN & MUTHEN|VARIABLE SET|CORRELATIONS AND MEAN SQUARE ERROR|LATENT CLASS MEMBERSHIP$|MINIMUM ROTATION|THE BEST LOGLIKELIHOOD|MODEL RESULTS USE|EVALUATED AT|INPUT READING TERMINATED|THE MODEL ESTIMATION TERMINATED|BASED ON|MODINDICES)/
const capsHeading = /^[A-Z][A-Z0-9 ,\-/()&.:']{3,}$/
const fitSub = /^(Chi-Square Test of Model Fit( for the Baseline Model)?|RMSEA \(|CFI\/TLI$|SRMR \(|WRMR \(|Information Criteria$|Loglikelihood$|Bayesian Posterior Predictive Checking)/
const resultSub = /^(Within Level|Between( \S+)? Level|Latent Class( Pattern)? [\w#]+$|Group \S+$|Categorical Latent Variables$|New\/Additional Parameters$|STDYX Standardization|STDY Standardization|STD Standardization|Average Latent Class Probabilities|Classification Quality)/

const keep = new Map([['R-SQUARE', 'R-square'], ['CFI/TLI', 'CFI/TLI']])
// Shorter names for long headings; the explanation gives the rest.
const short: [RegExp, string][] = [
  [/^RANDOM STARTS RESULTS/, 'Random starts'],
  [/^FINAL CLASS COUNTS AND PROPORTIONS FOR THE LATENT CLASSES/, 'Class counts'],
  [/^FINAL CLASS COUNTS AND PROPORTIONS FOR EACH LATENT CLASS VARIABLE/, 'Class counts per variable'],
  [/^FINAL CLASS COUNTS AND PROPORTIONS FOR THE LATENT CLASS PATTERNS/, 'Class pattern counts'],
  [/^LATENT CLASS INDICATOR MEANS AND PROBABILITIES/, 'Indicator means per class'],
  [/^LATENT CLASS INDICATOR ODDS RATIOS/, 'Indicator odds ratios'],
  [/^LOGISTIC REGRESSION ODDS RATIO RESULTS/, 'Odds ratios'],
  [/^ALTERNATIVE PARAMETERIZATIONS/, 'Alternative parameterizations'],
  [/^EQUALITY TESTS OF (\S+) ACROSS THE LATENT CLASSES/, 'Equality tests of $1'],
  [/^UNIVARIATE PROPORTIONS AND COUNTS/, 'Category proportions'],
  [/^COUNT PROPORTION OF ZERO/, 'Count proportions'],
  [/^LATENT TRANSITION PROBABILITIES/, 'Transition probabilities'],
  [/^TOTAL, TOTAL INDIRECT/, 'Indirect effects'],
  [/^STANDARDIZED MODEL RESULTS/, 'Standardized results'],
  [/^CLASSIFICATION OF INDIVIDUALS/, 'Most likely class'],
  [/^RMSEA/, 'RMSEA'],
  [/^SRMR/, 'SRMR'],
  [/^WRMR/, 'WRMR'],
  [/^Chi-Square Test of Model Fit for the Baseline Model/, 'Chi-square, baseline model'],
  [/^Chi-Square Test of Model Fit$/, 'Chi-square test'],
  [/^Average Latent Class Probabilities/, 'Average class probabilities'],
  [/^Bayesian Posterior Predictive Checking/, 'Posterior predictive check'],
]
const basedOn: [RegExp, string][] = [
  [/ESTIMATED MODEL/, 'estimated model'],
  [/POSTERIOR PROBABILITIES/, 'posterior probabilities'],
  [/MOST LIKELY/, 'most likely class'],
]
const acronyms = ['CFI', 'TLI', 'RMSEA', 'SRMR', 'WRMR', 'IRT', 'STDYX', 'STDY', 'STD', 'AIC', 'BIC', 'MODEL INDIRECT', 'SAVEDATA', 'EPC']

// pretty turns MODEL FIT INFORMATION into Model fit information, keeping acronyms.
export function pretty(h: string): string {
  const t = h.replace(/:$/, '').trim()
  if (keep.has(t)) return keep.get(t)!
  for (const [re, label] of short) {
    const m = t.match(re)
    if (m) return label.replace('$1', (m[1] ?? '').toLowerCase())
  }
  const tech = t.match(/^TECHNICAL (\d+) OUTPUT$/)
  if (tech) return `TECH${tech[1]}`
  if (!capsHeading.test(t)) return t.replace(/\s{2,}.*$/, '')
  let s = t.charAt(0) + t.slice(1).toLowerCase()
  for (const a of acronyms) s = s.replace(new RegExp(`\\b${a.toLowerCase()}\\b`, 'g'), a)
  return s.replace(/\br-square\b/g, 'R-square').replace(/\bfactor\(s\)/g, 'factors')
}

export function outline(out: string): Item[] {
  const lines = out.split(/\r?\n/)
  const items: Item[] = []
  const seen = new Map<string, number>()
  let started = false, inInput = false, parent = ''
  const err = lines.findIndex((l) => /^\s*\*\*\* ERROR/.test(l))
  const warns = lines.filter((l) => /^\s*\*\*\* WARNING/.test(l)).length
  const warn = lines.findIndex((l) => /^\s*\*\*\* WARNING/.test(l))
  if (err >= 0) items.push({ line: err + 1, label: 'Error', level: 1, tip: tipFor('*** ERROR'), tone: 'err' })
  else if (warn >= 0) items.push({ line: warn + 1, label: warns > 1 ? `${warns} warnings` : 'Warning', level: 1, tip: tipFor('*** WARNING'), tone: 'warn' })
  for (let i = 0; i < lines.length; i++) {
    const l = lines[i]
    if (!l || /^\s/.test(l) || l.length > 90) continue
    const t = l.trim()
    if (t === 'INPUT INSTRUCTIONS') { started = true; inInput = true }
    else if (inInput && (/^(INPUT READING TERMINATED|SUMMARY OF ANALYSIS|\*\*\*)/.test(t))) inInput = false
    if (!started || (inInput && t !== 'INPUT INSTRUCTIONS')) continue
    if (t === 'MUTHEN & MUTHEN') break
    let level: 1 | 2 | 0 = 0
    if (fitSub.test(t) && /FIT INFORMATION/.test(parent)) level = 2
    else if (resultSub.test(t) && /RESULTS|R-SQUARE|INTERVALS|EFFECTS|SOLUTION|CLASSIFICATION|PROBABILITY/.test(parent)) level = 2
    else if (capsHeading.test(t) && !notHeading.test(t) && !/\s{2,}-?\d/.test(t) && !/\.$/.test(t) && t !== 'CFI/TLI') level = 1
    if (!level) continue
    // Repeated headings, such as R-SQUARE FOR CLUSTER 1 to 36, are shown a few times only.
    const norm = t.replace(/\d+/g, 'N')
    const n = (seen.get(norm) ?? 0) + 1
    seen.set(norm, n)
    if (n > 6) continue
    if (level === 1) parent = t
    let label = pretty(t)
    // FINAL CLASS COUNTS ... is followed by BASED ON ..., which tells the three tables apart.
    const next = lines.slice(i + 1, i + 3).map((x) => x.trim()).find((x) => x)
    const b = next && /^BASED ON/.test(next) ? basedOn.find(([re]) => re.test(next)) : undefined
    if (b) label += ` (${b[1]})`
    items.push({ line: i + 1, label, level, tip: tipFor(t) })
  }
  return items
}

// The heading to open an output at: an error, a warning, else the fit, else the results.
export function firstStop(items: Item[]): Item | undefined {
  return items.find((s) => s.tone) ?? items.find((s) => /^Model fit/.test(s.label)) ?? items.find((s) => /^Model results/.test(s.label)) ?? items[0]
}
