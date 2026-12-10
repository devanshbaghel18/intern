package eligibility

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// AcademicSignals captures deterministic academic eligibility facts parsed from job text.
type AcademicSignals struct {
	EligibleAcademicYears   []int
	EligibleGraduationYears []int
	CurrentlyEnrolled       bool
	GraduateOnly            bool
	UndergradExplicit       bool
	AllYearsExplicit        bool
	UnrelatedDegreeOnly     bool
	DetectedDegreeTerms     []string
	Notes                   []string
}

var (
	reGradYear          = regexp.MustCompile(`\b(202[4-9]|203[0-5])\b`)
	reGradContext       = regexp.MustCompile(`(?i)(graduat|class\s+of|batch|pass\s*out|passing\s+out|cohort|degree\s+in|expected\s+in|completing)`)
	reYearsExperience   = regexp.MustCompile(`(?i)\b(\d+)\s*(\+)?\s*(years?|yrs?)\s+(of\s+)?(work\s+|industry\s+|professional\s+|relevant\s+|software\s+|hands-on\s+)?experience\b`)
	reExpRange          = regexp.MustCompile(`(?i)\b(\d+)\s*[-–to]+\s*(\d+)\s*(years?|yrs?|months?|mos?)\s+(of\s+)?experience\b`)
	reMonthsExperience  = regexp.MustCompile(`(?i)\b(\d+)\s*(\+)?\s*(months?|mos?)\s+(of\s+)?(work\s+|industry\s+|professional\s+|relevant\s+)?experience\b`)
	reAcademicFirst     = regexp.MustCompile(`(?i)\b(1st[\s-]+year|first[\s-]+year|freshman|freshmen)\b`)
	reAcademicSecond    = regexp.MustCompile(`(?i)\b(2nd[\s-]+year|second[\s-]+year|sophomore|sophomores)\b`)
	reAcademicThird     = regexp.MustCompile(`(?i)\b(3rd[\s-]+year|third[\s-]+year|penultimate[\s-]+year|penultimate|pre[\s-]+final[\s-]+year|pre[\s-]+final|rising\s+junior|junior\s+year|junior\s+standing|(?:college|university|undergraduate)\s+junior)\b`)
	reAcademicFourth    = regexp.MustCompile(`(?i)\b(4th[\s-]+year|fourth[\s-]+year|final[\s-]+year|senior\s+year|senior\s+standing|rising\s+senior)\b`)
	reCurrentlyEnrolled = regexp.MustCompile(`(?i)\b(currently\s+enrolled|enrolled\s+(?:in|as)\s+(?:a|an)?\s*(?:full[\s-]+time\s+)?(?:bachelor|undergraduate|b\.?\s*tech|b\.?\s*e\.?|degree|university|college)|pursuing\s+(?:a|an)?\s*(?:bachelor|undergraduate|b\.?\s*tech|b\.?\s*e\.?|cs|computer\s+science|engineering)\s*(?:degree)?)\b`)
	reGraduateOnly      = regexp.MustCompile(`(?i)\b(graduate[\s-]+only|graduates?\s+only|postgraduate[\s-]+only|master'?s\s+or\s+phd\s+only|ms\s*/\s*phd\s+only|phd\s+only|master'?s\s+students?\s+only|completed\s+(?:a\s+)?bachelor'?s\s+degree|recent\s+graduates?\s+only|must\s+have\s+graduated|already\s+graduated)\b`)
	reUndergradTerms    = regexp.MustCompile(`(?i)\b(b\.?\s*tech|b\.?\s*e\.?|b\.?\s*sc|bachelor'?s|undergraduate|undergrad|bs/ba|b\.?\s*s\.?)\b`)
	reAllYears          = regexp.MustCompile(`(?i)\b(all\s+(?:academic\s+)?years|any\s+(?:academic\s+)?year|1st[\s-]+4th\s+year|open\s+to\s+all\s+undergraduates?)\b`)
	reUnrelatedDegree   = regexp.MustCompile(`(?i)\b(mba\s+only|llb\s+only|mbbs\s+only|medical\s+degree\s+required|law\s+degree\s+required)\b`)
	reFalsePos202X      = regexp.MustCompile(`(?i)(iso\s*202\d|rfc\s*202\d|copyright\s*(©|\(c\))?\s*202\d|©\s*202\d|202\d[-/]\d{2}[-/]\d{2}|202\d[- ]bit)`)
)

// ParseAcademicEligibility extracts deterministic academic year, graduation year, and degree signals.
func ParseAcademicEligibility(title, description string) AcademicSignals {
	combined := title + "\n" + description
	var sig AcademicSignals
	yearSet := make(map[int]bool)

	if reAllYears.MatchString(combined) {
		sig.AllYearsExplicit = true
		for y := 1; y <= 4; y++ {
			yearSet[y] = true
		}
		sig.Notes = append(sig.Notes, "posting explicitly open to all undergraduate years")
	}
	if reAcademicFirst.MatchString(combined) {
		yearSet[1] = true
		sig.Notes = append(sig.Notes, "mentions 1st-year/freshman")
	}
	if reAcademicSecond.MatchString(combined) {
		yearSet[2] = true
		sig.Notes = append(sig.Notes, "mentions 2nd-year/sophomore")
	}
	if reAcademicThird.MatchString(combined) {
		yearSet[3] = true
		sig.Notes = append(sig.Notes, "mentions 3rd-year/penultimate/junior standing")
	}
	if reAcademicFourth.MatchString(combined) {
		yearSet[4] = true
		sig.Notes = append(sig.Notes, "mentions 4th-year/final-year/senior standing")
	}

	for y := range yearSet {
		sig.EligibleAcademicYears = append(sig.EligibleAcademicYears, y)
	}
	sort.Ints(sig.EligibleAcademicYears)

	if reCurrentlyEnrolled.MatchString(combined) {
		sig.CurrentlyEnrolled = true
		sig.Notes = append(sig.Notes, "mentions currently enrolled student")
	}
	if reGraduateOnly.MatchString(combined) {
		sig.GraduateOnly = true
		sig.Notes = append(sig.Notes, "posting restricted to graduates or postgraduates")
	}
	if reUndergradTerms.MatchString(combined) {
		sig.UndergradExplicit = true
		matches := reUndergradTerms.FindAllString(combined, -1)
		seen := make(map[string]bool)
		for _, m := range matches {
			norm := strings.ToLower(strings.TrimSpace(m))
			if !seen[norm] {
				seen[norm] = true
				sig.DetectedDegreeTerms = append(sig.DetectedDegreeTerms, norm)
			}
		}
	}
	if reUnrelatedDegree.MatchString(combined) {
		sig.UnrelatedDegreeOnly = true
		sig.Notes = append(sig.Notes, "posting requires non-engineering degree")
	}

	// Extract graduation years only near graduation/cohort context or line-level graduation phrasing.
	cleaned := reFalsePos202X.ReplaceAllString(combined, " ")
	gradSet := make(map[int]bool)
	for _, line := range strings.Split(cleaned, "\n") {
		if !reGradContext.MatchString(line) {
			continue
		}
		for _, m := range reGradYear.FindAllString(line, -1) {
			yr, err := strconv.Atoi(m)
			if err == nil && yr >= 2024 && yr <= 2035 {
				gradSet[yr] = true
			}
		}
	}
	for yr := range gradSet {
		sig.EligibleGraduationYears = append(sig.EligibleGraduationYears, yr)
	}
	sort.Ints(sig.EligibleGraduationYears)

	return sig
}

// ParseRequiredExperienceMonths extracts minimum required prior work experience in months from text.
// Returns nil when no explicit prior experience requirement is stated.
func ParseRequiredExperienceMonths(title, description string) *int {
	combined := title + "\n" + description

	if m := reExpRange.FindStringSubmatch(combined); len(m) >= 4 {
		low, err := strconv.Atoi(m[1])
		if err == nil {
			unit := strings.ToLower(m[3])
			if strings.HasPrefix(unit, "y") {
				low *= 12
			}
			return &low
		}
	}

	maxMonths := -1
	for _, m := range reYearsExperience.FindAllStringSubmatch(combined, -1) {
		yrs, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		months := yrs * 12
		if months > maxMonths {
			maxMonths = months
		}
	}
	for _, m := range reMonthsExperience.FindAllStringSubmatch(combined, -1) {
		mos, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		if mos > maxMonths {
			maxMonths = mos
		}
	}
	if maxMonths >= 0 {
		return &maxMonths
	}
	return nil
}
