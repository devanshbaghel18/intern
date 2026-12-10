package eligibility

import (
	"fmt"
	"math"
	"strings"

	"github.com/devansh/internpilot/internal/domain"
)

const standardMonthlyHours = 160.0

// StipendEvaluation summarizes stipend normalization and eligibility outcome.
type StipendEvaluation struct {
	MonthlyAmountInTarget *int64
	TargetCurrency        string
	Outcome               domain.EligibilityOutcome
	Reason                string
	Evidence              string
}

// EvaluateStipend normalizes job compensation to monthly target currency using ONLY
// user-configured conversion rates in prefs.CurrencyConversionRates (never inventing FX rates).
func EvaluateStipend(job domain.Job, prefs domain.Preferences) StipendEvaluation {
	targetCurrency := strings.ToUpper(strings.TrimSpace(prefs.StipendCurrency))
	if targetCurrency == "" {
		targetCurrency = "INR"
	}

	// Detect explicit unpaid posting.
	if (job.StipendPeriod != nil && *job.StipendPeriod == domain.StipendUnpaid) ||
		(job.StipendAmount != nil && *job.StipendAmount == 0 && job.StipendPeriod != nil && *job.StipendPeriod != domain.StipendUnspecified) {
		if !prefs.AllowUnpaid {
			return StipendEvaluation{
				TargetCurrency: targetCurrency,
				Outcome:        domain.EligibilityFail,
				Reason:         "posting is unpaid and candidate preferences disallow unpaid internships",
				Evidence:       "stipend=unpaid",
			}
		}
		zero := int64(0)
		return StipendEvaluation{
			MonthlyAmountInTarget: &zero,
			TargetCurrency:        targetCurrency,
			Outcome:               domain.EligibilityPass,
			Reason:                "posting is unpaid and candidate preferences allow unpaid internships",
			Evidence:              "stipend=unpaid",
		}
	}

	// Handle undisclosed or unspecified stipend.
	if job.StipendAmount == nil || (job.StipendPeriod != nil && *job.StipendPeriod == domain.StipendUnspecified) {
		if prefs.AllowUndisclosedStipend {
			return StipendEvaluation{
				TargetCurrency: targetCurrency,
				Outcome:        domain.EligibilityPass,
				Reason:         "stipend undisclosed and candidate preferences allow undisclosed stipends",
				Evidence:       "stipend=undisclosed",
			}
		}
		return StipendEvaluation{
			TargetCurrency: targetCurrency,
			Outcome:        domain.EligibilityNeedsReview,
			Reason:         "stipend is undisclosed or unspecified; requires user review",
			Evidence:       "stipend=undisclosed",
		}
	}

	// Normalize period to monthly in job's native currency.
	rawAmount := float64(*job.StipendAmount)
	period := domain.StipendMonthly
	if job.StipendPeriod != nil {
		period = *job.StipendPeriod
	}

	var monthlyNative float64
	switch period {
	case domain.StipendMonthly:
		monthlyNative = rawAmount
	case domain.StipendAnnually:
		monthlyNative = rawAmount / 12.0
	case domain.StipendHourly:
		monthlyNative = rawAmount * standardMonthlyHours
	default:
		return StipendEvaluation{
			TargetCurrency: targetCurrency,
			Outcome:        domain.EligibilityNeedsReview,
			Reason:         fmt.Sprintf("unsupported or unspecified stipend period %q", period),
			Evidence:       fmt.Sprintf("amount=%d period=%s", *job.StipendAmount, period),
		}
	}

	jobCurrency := targetCurrency
	if job.StipendCurrency != nil && strings.TrimSpace(*job.StipendCurrency) != "" {
		jobCurrency = strings.ToUpper(strings.TrimSpace(*job.StipendCurrency))
	}

	var monthlyTarget float64
	if jobCurrency == targetCurrency {
		monthlyTarget = monthlyNative
	} else {
		rate, ok := lookupFXRate(prefs.CurrencyConversionRates, jobCurrency, targetCurrency)
		if !ok {
			return StipendEvaluation{
				TargetCurrency: targetCurrency,
				Outcome:        domain.EligibilityNeedsReview,
				Reason:         fmt.Sprintf("stipend is in %s and no user-configured FX rate to %s is available", jobCurrency, targetCurrency),
				Evidence:       fmt.Sprintf("%.2f %s/month", monthlyNative, jobCurrency),
			}
		}
		monthlyTarget = monthlyNative * rate
	}

	rounded := int64(math.Round(monthlyTarget))
	evidence := fmt.Sprintf("normalized=%.0f %s/month (source=%d %s/%s)", math.Round(monthlyTarget), targetCurrency, *job.StipendAmount, jobCurrency, period)

	if prefs.MinStipendMonthly == nil {
		return StipendEvaluation{
			MonthlyAmountInTarget: &rounded,
			TargetCurrency:        targetCurrency,
			Outcome:               domain.EligibilityPass,
			Reason:                "no minimum monthly stipend configured by candidate",
			Evidence:              evidence,
		}
	}

	if rounded < *prefs.MinStipendMonthly {
		return StipendEvaluation{
			MonthlyAmountInTarget: &rounded,
			TargetCurrency:        targetCurrency,
			Outcome:               domain.EligibilityFail,
			Reason:                fmt.Sprintf("normalized monthly stipend %d %s is below candidate minimum %d %s", rounded, targetCurrency, *prefs.MinStipendMonthly, targetCurrency),
			Evidence:              evidence,
		}
	}

	return StipendEvaluation{
		MonthlyAmountInTarget: &rounded,
		TargetCurrency:        targetCurrency,
		Outcome:               domain.EligibilityPass,
		Reason:                fmt.Sprintf("normalized monthly stipend %d %s meets candidate minimum %d %s", rounded, targetCurrency, *prefs.MinStipendMonthly, targetCurrency),
		Evidence:              evidence,
	}
}

func lookupFXRate(rates map[string]float64, fromCurrency, toCurrency string) (float64, bool) {
	if len(rates) == 0 {
		return 0, false
	}
	pairKey := fromCurrency + "_" + toCurrency
	slashKey := fromCurrency + "/" + toCurrency
	for k, v := range rates {
		if v <= 0 {
			continue
		}
		upper := strings.ToUpper(strings.TrimSpace(k))
		if upper == fromCurrency || upper == pairKey || upper == slashKey {
			return v, true
		}
	}
	return 0, false
}
