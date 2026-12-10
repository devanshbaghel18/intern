package eligibility

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/devansh/internpilot/internal/domain"
)

var cityAliases = map[string]string{
	"bengaluru": "bengaluru",
	"bangalore": "bengaluru",
	"blr":       "bengaluru",
	"noida":     "noida",
	"delhi":     "delhi",
	"new delhi": "delhi",
	"delhi ncr": "delhi ncr",
	"ncr":       "delhi ncr",
	"gurgaon":   "gurugram",
	"gurugram":  "gurugram",
	"mumbai":    "mumbai",
	"bombay":    "mumbai",
	"hyderabad": "hyderabad",
	"pune":      "pune",
	"chennai":   "chennai",
}

var ncrCities = map[string]bool{
	"delhi":     true,
	"noida":     true,
	"gurugram":  true,
	"delhi ncr": true,
}

var indianGeoTerms = map[string]bool{
	"india":     true,
	"bengaluru": true,
	"noida":     true,
	"delhi":     true,
	"delhi ncr": true,
	"gurugram":  true,
	"mumbai":    true,
	"hyderabad": true,
	"pune":      true,
	"chennai":   true,
	"kolkata":   true,
	"ahmedabad": true,
}

var (
	reRemoteGlobal  = regexp.MustCompile(`(?i)\b(fully\s+remote|remote\s*[-–(]?\s*(anywhere|global|worldwide)|work\s+from\s+anywhere)\b`)
	reRemoteCountry = regexp.MustCompile(`(?i)\bremote\s*[-–(:/]?\s*(us|usa|united\s+states|uk|united\s+kingdom|europe|eu|emea|apac|canada|germany|singapore|australia|latam)\b`)
	reForeignOnly   = regexp.MustCompile(`(?i)\b(us[\s-]+only|united\s+states\s+only|must\s+be\s+located\s+in\s+(?:the\s+)?(?:us|usa|uk|canada|europe|germany)|work\s+authorization\s+in\s+(?:the\s+)?(?:us|usa|uk|canada))\b`)
	reRemoteIndia   = regexp.MustCompile(`(?i)\b(remote\s*[-–(:/]?\s*india|india\s*[-–(]?\s*remote)\b`)
)

// EvaluateWorkMode checks whether the posting's work mode is allowed by candidate preferences.
func EvaluateWorkMode(job domain.Job, prefs domain.Preferences) domain.RequirementCheck {
	if len(prefs.AllowedWorkModes) == 0 {
		if job.WorkMode == "" || job.WorkMode == domain.WorkModeUnknown {
			return domain.RequirementCheck{
				Rule:    "work_mode",
				Outcome: domain.EligibilityUnknown,
				Reason:  "job work mode is unknown",
			}
		}
		return domain.RequirementCheck{
			Rule:     "work_mode",
			Outcome:  domain.EligibilityPass,
			Reason:   fmt.Sprintf("work mode %s accepted (no restriction configured)", job.WorkMode),
			Evidence: string(job.WorkMode),
		}
	}

	if job.WorkMode == "" || job.WorkMode == domain.WorkModeUnknown {
		return domain.RequirementCheck{
			Rule:    "work_mode",
			Outcome: domain.EligibilityUnknown,
			Reason:  "job work mode is unknown and cannot be verified against allowed work modes",
		}
	}

	for _, allowed := range prefs.AllowedWorkModes {
		if allowed == job.WorkMode {
			return domain.RequirementCheck{
				Rule:     "work_mode",
				Outcome:  domain.EligibilityPass,
				Reason:   fmt.Sprintf("work mode %s is allowed by candidate preferences", job.WorkMode),
				Evidence: string(job.WorkMode),
			}
		}
	}

	return domain.RequirementCheck{
		Rule:     "work_mode",
		Outcome:  domain.EligibilityFail,
		Reason:   fmt.Sprintf("work mode %s is not in candidate allowed work modes", job.WorkMode),
		Evidence: string(job.WorkMode),
	}
}

// EvaluateLocation evaluates remote geo compatibility and city alignment for hybrid/onsite roles.
func EvaluateLocation(job domain.Job, profile domain.CandidateProfile, prefs domain.Preferences) domain.RequirementCheck {
	locText := strings.TrimSpace(derefString(job.LocationRaw))
	combinedLoc := strings.TrimSpace(locText + " " + strings.Join(job.NormalizedLocations, " "))
	combinedFull := combinedLoc + "\n" + job.Title + "\n" + job.Description

	candidateGeoIndia := isCandidateInIndia(profile, prefs)

	// Check explicit foreign-country remote restrictions first.
	if reForeignOnly.MatchString(combinedFull) || reRemoteCountry.MatchString(combinedLoc) || (job.WorkMode == domain.WorkModeRemote && reRemoteCountry.MatchString(combinedFull)) {
		if candidateGeoIndia {
			return domain.RequirementCheck{
				Rule:     "location",
				Outcome:  domain.EligibilityFail,
				Reason:   "posting is restricted to a non-India remote region/country",
				Evidence: combinedLoc,
			}
		}
	}

	if job.WorkMode == domain.WorkModeRemote {
		if reRemoteIndia.MatchString(combinedFull) {
			if candidateGeoIndia {
				return domain.RequirementCheck{
					Rule:     "location",
					Outcome:  domain.EligibilityPass,
					Reason:   "remote in India matches candidate geography",
					Evidence: combinedLoc,
				}
			}
			return domain.RequirementCheck{
				Rule:     "location",
				Outcome:  domain.EligibilityFail,
				Reason:   "remote India role does not match candidate geography",
				Evidence: combinedLoc,
			}
		}
		if reRemoteGlobal.MatchString(combinedFull) || len(job.NormalizedLocations) == 0 && locText == "" {
			if locText == "" && len(job.NormalizedLocations) == 0 && !reRemoteGlobal.MatchString(combinedFull) {
				return domain.RequirementCheck{
					Rule:     "location",
					Outcome:  domain.EligibilityPass,
					Reason:   "remote role with no country restriction detected",
					Evidence: "remote",
				}
			}
			return domain.RequirementCheck{
				Rule:     "location",
				Outcome:  domain.EligibilityPass,
				Reason:   "fully remote posting matches candidate",
				Evidence: combinedLoc,
			}
		}
		// Remote role mentioning a city or India.
		if matchesAnyNormalizedCity(job, profile, prefs) || (candidateGeoIndia && containsIndiaSignal(combinedLoc)) {
			return domain.RequirementCheck{
				Rule:     "location",
				Outcome:  domain.EligibilityPass,
				Reason:   "remote role location aligns with candidate region/cities",
				Evidence: combinedLoc,
			}
		}
		if strings.EqualFold(locText, "remote") {
			return domain.RequirementCheck{
				Rule:     "location",
				Outcome:  domain.EligibilityPass,
				Reason:   "remote role without incompatible regional restriction",
				Evidence: locText,
			}
		}
		return domain.RequirementCheck{
			Rule:     "location",
			Outcome:  domain.EligibilityNeedsReview,
			Reason:   fmt.Sprintf("remote role specifies location %q; verify regional eligibility", locText),
			Evidence: combinedLoc,
		}
	}

	// Hybrid / Onsite / Unknown work mode requires city alignment.
	if len(job.NormalizedLocations) == 0 && locText == "" {
		return domain.RequirementCheck{
			Rule:    "location",
			Outcome: domain.EligibilityUnknown,
			Reason:  "job location is unspecified",
		}
	}

	if matchesAnyNormalizedCity(job, profile, prefs) {
		return domain.RequirementCheck{
			Rule:     "location",
			Outcome:  domain.EligibilityPass,
			Reason:   "job city matches candidate location or preferred cities",
			Evidence: combinedLoc,
		}
	}

	return domain.RequirementCheck{
		Rule:     "location",
		Outcome:  domain.EligibilityFail,
		Reason:   fmt.Sprintf("job location %q does not match candidate location or preferred cities", combinedLoc),
		Evidence: combinedLoc,
	}
}

// NormalizeCity normalizes common Indian city aliases.
func NormalizeCity(city string) string {
	c := strings.ToLower(strings.TrimSpace(city))
	c = strings.Trim(c, ",.")
	if alias, ok := cityAliases[c]; ok {
		return alias
	}
	for k, alias := range cityAliases {
		if strings.Contains(c, k) {
			return alias
		}
	}
	return c
}

func matchesAnyNormalizedCity(job domain.Job, profile domain.CandidateProfile, prefs domain.Preferences) bool {
	candCities := make(map[string]bool)
	if profile.Location != "" {
		candCities[NormalizeCity(profile.Location)] = true
	}
	for _, c := range prefs.PreferredCities {
		nc := NormalizeCity(c)
		if nc != "" && nc != "remote" {
			candCities[nc] = true
		}
	}
	if len(candCities) == 0 {
		return false
	}

	jobLocs := append([]string{}, job.NormalizedLocations...)
	if job.LocationRaw != nil && *job.LocationRaw != "" {
		for _, part := range strings.Split(*job.LocationRaw, ",") {
			jobLocs = append(jobLocs, part)
		}
	}
	for _, jl := range jobLocs {
		nj := NormalizeCity(jl)
		if nj == "" {
			continue
		}
		if candCities[nj] {
			return true
		}
		if nj == "delhi ncr" {
			for cc := range candCities {
				if ncrCities[cc] {
					return true
				}
			}
		}
		if candCities["delhi ncr"] && ncrCities[nj] {
			return true
		}
	}
	return false
}

func isCandidateInIndia(profile domain.CandidateProfile, prefs domain.Preferences) bool {
	if containsIndiaSignal(profile.Location) {
		return true
	}
	for _, c := range prefs.PreferredCities {
		if containsIndiaSignal(c) {
			return true
		}
	}
	return strings.EqualFold(prefs.StipendCurrency, "INR")
}

func containsIndiaSignal(s string) bool {
	lower := strings.ToLower(s)
	if strings.Contains(lower, "india") {
		return true
	}
	norm := NormalizeCity(s)
	return indianGeoTerms[norm]
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
