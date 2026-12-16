// Short explanations of Mplus commands, options and values, for hover help and
// completion. At most two sentences each; the User's Guide chapter says where to read on.

export type Help = { text: string; ch?: number }

const ch = (n: number) => (text: string): Help => ({ text, ch: n })
const c15 = ch(15), c16 = ch(16), c17 = ch(17), c18 = ch(18), c19 = ch(19)

export const commandHelp: Record<string, Help> = {
  TITLE: c15('A title for the output. Mplus prints it as it is and ignores it otherwise.'),
  DATA: c15('Where the data are and how they are stored. With Ninety, FILE can be a .sav, .xlsx or .csv file.'),
  VARIABLE: c15('The names of the variables, which ones the model uses, and their special roles, such as categorical outcomes or the cluster variable. Ninety writes NAMES and USEVARIABLES for you.'),
  DEFINE: c15('New variables computed from existing ones, such as sums, means or centered scores. Variables you define must be added at the end of USEVARIABLES.'),
  ANALYSIS: c16('The type of analysis and how Mplus estimates it, such as TYPE, ESTIMATOR and the number of random starts.'),
  MODEL: c17('The model itself: factors with BY, regressions with ON, covariances with WITH, and means or thresholds in square brackets.'),
  'MODEL INDIRECT': c17('Indirect effects to estimate, such as y IND x for all paths from x to y, or y IND m x for the path through m.'),
  'MODEL CONSTRAINT': c17('Equations between labeled parameters, and new parameters defined with NEW, such as an indirect effect a*b.'),
  'MODEL TEST': c17('A Wald test of restrictions on labeled parameters, for example that two paths are equal.'),
  'MODEL PRIORS': c17('Prior distributions for parameters in a Bayesian analysis.'),
  'MODEL POPULATION': c19('The population model that generates the data in a Monte Carlo study.'),
  OUTPUT: c18('Extra output, such as standardized results, modification indices or confidence intervals.'),
  SAVEDATA: c18('Saves data or results to a file, such as factor scores or class membership.'),
  PLOT: c18('Requests plots, which open in the Mplus Editor with the Plot button.'),
  MONTECARLO: c19('Settings for a Monte Carlo simulation: the number of observations, replications and the seed.'),
}

type Opt = Help & { values?: Record<string, string> }

export const optionHelp: Record<string, Record<string, Opt>> = {
  DATA: {
    FILE: c15('The data file. Ninety reads .sav, .xlsx and .csv files and gives Mplus a .dat file with the right names.'),
    FORMAT: c15('How the values are laid out in the file. FREE, the default, means separated by spaces, commas or tabs.'),
    TYPE: c15('What the file holds: INDIVIDUAL data (the default), or a summary such as a covariance or correlation matrix.'),
    NOBSERVATIONS: c15('The sample size, needed when the data are a summary matrix instead of individual cases.'),
    LISTWISE: c15('With ON, cases with a missing value on any analysis variable are removed. The default uses all available data (FIML).'),
  },
  VARIABLE: {
    NAMES: c15('The names of all columns in the data file, in order. Ninety writes it from the data file, so you can leave it out.'),
    USEVARIABLES: c15('The variables the analysis uses. Ninety writes it from the model when you leave it out.'),
    USEOBSERVATIONS: c15('Selects cases, for example USEOBSERVATIONS = sex EQ 1; for girls only.'),
    MISSING: c15('The value or symbol that means missing, such as MISSING = ALL (-999);. Ninety writes MISSING itself for data files with empty cells.'),
    CATEGORICAL: c15('Binary and ordered categorical dependent variables. Mplus then models thresholds instead of means, and WLSMV becomes the default estimator.'),
    NOMINAL: c15('Unordered categorical dependent variables, modeled with multinomial logistic regression.'),
    COUNT: c15('Count dependent variables, modeled with Poisson regression or, with (nb), negative binomial.'),
    CENSORED: c15('Censored dependent variables, such as scores piled up at a floor (b) or ceiling (a).'),
    GROUPING: c15('The variable that defines groups for a multiple-group analysis, with labels, such as GROUPING = sex (0 = boys 1 = girls);.'),
    IDVARIABLE: c15('The variable that identifies each case. Saved files then keep it, so you can merge them back.'),
    CLUSTER: c15('The cluster variable, such as class or school. Used with TYPE = TWOLEVEL or COMPLEX.'),
    WITHIN: c15('Variables measured and modeled at the individual level only, such as a student covariate.'),
    BETWEEN: c15('Variables measured at the cluster level, with one value per cluster, such as class size.'),
    WEIGHT: c15('The sampling weight of each case.'),
    AUXILIARY: c15('Variables that are not in the model but help with missing data or are compared across latent classes.'),
    CLASSES: c15('The latent class variable and its number of classes in a mixture model, such as CLASSES = c (3);.'),
    KNOWNCLASS: c15('A latent class variable whose membership is known from an observed variable.'),
    TSCORES: c15('Individually varying times of observation for growth models with TYPE = RANDOM.'),
    LAGGED: c15('Variables with lags for a time-series (DSEM) model.'),
    TINTERVAL: c15('The time interval between observations in a DSEM model with uneven timing.'),
    STRATIFICATION: c15('The stratification variable of a complex survey design.'),
    CENTERING: c15('Centers variables at the grand mean or the group (cluster) mean.'),
  },
  DEFINE: {},
  ANALYSIS: {
    TYPE: { ...c16('The kind of analysis. Combine them where it makes sense, such as TYPE = TWOLEVEL RANDOM;.'), values: {
      GENERAL: 'A single-level model without latent classes. This is the default.',
      BASIC: 'Sample statistics only, without a model. Useful to check the data first.',
      MIXTURE: 'A model with latent classes, such as latent profile or latent class analysis.',
      TWOLEVEL: 'A multilevel model with a within and a between level, for example students in classes.',
      THREELEVEL: 'A multilevel model with three levels, for example measurements in students in classes.',
      CROSSCLASSIFIED: 'A multilevel model with two cluster variables that are not nested, estimated with Bayes.',
      COMPLEX: 'Corrects standard errors and chi-square for clustering, weights or strata without modeling the levels.',
      RANDOM: 'Allows random slopes, with the | symbol in MODEL.',
      EFA: 'Exploratory factor analysis for a range of factors, such as TYPE = EFA 1 4;.',
      MISSING: 'Older keyword for missing-data estimation, which is now the default.',
      IMPUTATION: 'Analysis of several imputed data sets, with results combined over them.',
    } },
    ESTIMATOR: { ...c16('How Mplus estimates the model. The default depends on the analysis and on whether outcomes are categorical.'), values: {
      ML: 'Maximum likelihood, with conventional standard errors. Assumes normal data for continuous outcomes.',
      MLR: 'Maximum likelihood with robust standard errors and chi-square. Robust to non-normal data and the usual choice for continuous items.',
      MLM: 'Maximum likelihood with the Satorra-Bentler chi-square. Needs complete data.',
      MLMV: 'Maximum likelihood with a mean- and variance-adjusted chi-square. Needs complete data.',
      MLF: 'Maximum likelihood with standard errors based on first-order derivatives.',
      WLSMV: 'Weighted least squares for categorical outcomes, with a mean- and variance-adjusted chi-square. The default with CATEGORICAL.',
      WLSM: 'Weighted least squares with a mean-adjusted chi-square.',
      WLS: 'Weighted least squares with a full weight matrix. Needs large samples.',
      ULS: 'Unweighted least squares.',
      ULSMV: 'Unweighted least squares with a mean- and variance-adjusted chi-square. An alternative to WLSMV for categorical outcomes.',
      BAYES: 'Bayesian estimation, with posterior distributions and credibility intervals.',
      GLS: 'Generalized least squares.',
      MUML: 'Muthén’s limited-information estimator for two-level models.',
    } },
    PARAMETERIZATION: { ...c16('How categorical outcomes are scaled with WLSMV: DELTA (the default) or THETA. THETA makes the residual variances of categorical outcomes parameters, for example to test their invariance.'), values: {
      DELTA: 'Scales by the total variance of the latent response variables. The default.',
      THETA: 'Scales by the residual variances, which then appear in the model.',
    } },
    LINK: { ...c16('The link function for categorical outcomes with maximum likelihood: LOGIT (the default) or PROBIT.'), values: { LOGIT: 'Logistic regression.', PROBIT: 'Probit regression.' } },
    ALGORITHM: c16('The optimization algorithm, such as EM, EMA, FS, ODLL or INTEGRATION. The default usually works.'),
    INTEGRATION: c16('Numerical integration for models with categorical outcomes and latent variables, such as INTEGRATION = MONTECARLO;. More points take longer.'),
    STARTS: c16('Random starts for mixture models: initial sets and final optimizations, such as STARTS = 500 100;. Check that the best loglikelihood is replicated.'),
    STITERATIONS: c16('Iterations for each set of starting values in the initial stage.'),
    PROCESSORS: c16('The number of processors Mplus uses, which speeds up random starts and Bayes.'),
    BOOTSTRAP: c16('The number of bootstrap draws, for example for confidence intervals of indirect effects with CINTERVAL (BOOTSTRAP).'),
    ROTATION: c16('The rotation in exploratory factor analysis. GEOMIN, oblique, is the default.'),
    ITERATIONS: c16('The maximum number of iterations.'),
    CONVERGENCE: c16('The convergence criterion.'),
    MODEL: c16('Measurement invariance models in one run, such as MODEL = CONFIGURAL METRIC SCALAR; with GROUPING.'),
    CHAINS: c16('The number of Markov chains with Bayes. The default is 2.'),
    BITERATIONS: c16('The minimum and maximum number of iterations with Bayes, such as BITERATIONS = 50000 (5000);.'),
    FBITERATIONS: c16('A fixed number of iterations with Bayes.'),
    THIN: c16('Keeps every nth iteration with Bayes.'),
    POINT: c16('The Bayesian point estimate: MEDIAN (the default), MEAN or MODE.'),
    DISTRIBUTION: c16('The distribution of continuous outcomes, such as SKEWT for skew-t models.'),
    LRTSTARTS: c16('Random starts for the bootstrapped likelihood ratio test (TECH14).'),
    COVERAGE: c16('The minimum covariance coverage. Mplus stops when a pair of variables has less.'),
    ESTBASELINE: c16('Whether the baseline model for CFI and TLI is estimated.'),
  },
  OUTPUT: {
    SAMPSTAT: c18('Sample statistics: means, covariances and correlations of the analysis variables.'),
    STANDARDIZED: c18('All three standardizations: STDYX, STDY and STD.'),
    STDYX: c18('Results with all variables standardized. Use these for continuous covariates.'),
    STDY: c18('Results with outcomes standardized and covariates in their own units. Use these for binary covariates, such as gender.'),
    STD: c18('Results with only the latent variables standardized.'),
    MODINDICES: c18('Modification indices: how much the chi-square would drop if a fixed parameter were freed. MODINDICES (3.84) shows only those above 3.84.'),
    RESIDUAL: c18('Differences between observed and model-estimated means and covariances.'),
    CINTERVAL: c18('Confidence intervals. CINTERVAL (BOOTSTRAP) gives bootstrap intervals, often used for indirect effects.'),
    TECH1: c18('The number and starting value of each free parameter. Error messages refer to these numbers.'),
    TECH4: c18('Means, covariances and correlations of the latent variables.'),
    TECH8: c18('The progress of the estimation, iteration by iteration. Useful when a model does not converge.'),
    TECH10: c18('Fit for each item, pair of items and response pattern of categorical outcomes.'),
    TECH11: c18('The Lo-Mendell-Rubin test, comparing the model with a model with one class less.'),
    TECH14: c18('The bootstrapped likelihood ratio test, comparing the model with a model with one class less.'),
    SVALUES: c18('The estimates written as MODEL statements, ready to paste as starting values.'),
    PATTERNS: c18('The missing data patterns and how often each occurs.'),
    FSDETERMINACY: c18('Factor determinacy: the correlation between estimated and true factor scores.'),
  },
  SAVEDATA: {
    FILE: c18('The file the data or results are saved to.'),
    SAVE: c18('What to save with the data, such as FSCORES (factor scores) or CPROBABILITIES (class probabilities).'),
    RESULTS: c18('Saves the estimates, standard errors and fit to a file.'),
    ESTIMATES: c18('Saves the estimates to a file, for example as starting values for another run.'),
    MISSFLAG: c18('The value written for missing data in the saved file.'),
    FORMAT: c18('The format of the saved file.'),
    BPARAMETERS: c18('Saves the Bayesian draws of the parameters.'),
  },
  PLOT: {
    TYPE: { ...c18('Which plots to prepare. PLOT3 gives the most, including descriptive plots.'), values: {
      PLOT1: 'Histograms and scatterplots of the sample data.',
      PLOT2: 'Model-based plots, such as estimated means and item characteristic curves.',
      PLOT3: 'All plots of PLOT1 and PLOT2, and more.',
    } },
    SERIES: c18('The variables and time scores for plots of growth curves.'),
  },
  MONTECARLO: {
    NAMES: c19('The names of the variables to generate.'),
    NOBSERVATIONS: c19('The sample size of each generated data set.'),
    NREPS: c19('The number of replications.'),
    SEED: c19('The random seed, so the run can be repeated.'),
  },
}

export const keywordHelp: Record<string, Help> = {
  BY: c17('Defines a factor: f BY y1-y4; means f is measured by y1 to y4. The first loading is fixed at 1 by default.'),
  ON: c17('A regression: y ON x; means y is regressed on x.'),
  WITH: c17('A covariance or correlation: y1 WITH y2;. For factors and residuals of dependent variables, it is a residual covariance.'),
  PON: c17('Pairs regressions in order: y1 y2 PON x1 x2; means y1 ON x1 and y2 ON x2.'),
  PWITH: c17('Pairs covariances in order: y1 y2 PWITH y3 y4; means y1 WITH y3 and y2 WITH y4.'),
  XWITH: c17('An interaction between latent variables, such as int | f1 XWITH f2;. Needs TYPE = RANDOM.'),
  IND: c17('In MODEL INDIRECT, the indirect effects from a predictor to an outcome.'),
  VIA: c17('In MODEL INDIRECT, the indirect effects that go through a given mediator.'),
  MOD: c17('In MODEL INDIRECT, an indirect effect moderated by another variable.'),
  NEW: c17('In MODEL CONSTRAINT, defines a new parameter, such as NEW(ind); ind = a*b;.'),
}

export const symbolHelp: Record<string, string> = {
  '@': 'Fixes a parameter at a value, such as y1@1 or f@1.',
  '*': 'Frees a parameter, with an optional starting value, such as y1* or y2*0.5.',
  '|': 'Defines a random slope or a growth model, such as s | y ON x; or i s | y1@0 y2@1 y3@2;.',
  '[': 'Square brackets refer to means, intercepts and thresholds, such as [y1] or [u1$1].',
  '$': 'A threshold of a categorical variable: u1$1 is its first threshold.',
}

// sectionAt finds the command a position falls under, such as ANALYSIS or MODEL INDIRECT.
export function sectionAt(text: string): string {
  const re = /^[ \t]*([A-Za-z]+(?:[ \t]+[A-Za-z]+)?)[ \t]*:/gm
  let last = ''
  for (let m; (m = re.exec(text));) {
    const name = m[1].toUpperCase().replace(/\s+/, ' ')
    const first = name.split(' ')[0]
    if (commandHelp[name]) last = name
    else if (commandHelp[first] && first.length >= 4) last = first
    else if (first.length >= 4 && Object.keys(commandHelp).some((c) => c.startsWith(first))) last = Object.keys(commandHelp).find((c) => c.startsWith(first))!
  }
  return last
}

export const guide = (h: Help) => (h.ch ? `User’s Guide, chapter ${h.ch}` : '')
