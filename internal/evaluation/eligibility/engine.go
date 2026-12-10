package eligibility

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
)

// Result contains the deterministic outcome across all 11 hard eligibility filters.
type Result struct {
	Outcome           domain.EligibilityOutcome
	Checks            []domain.RequirementCheck
	RejectionReasons  []string
	UnknownConditions []string
	NormalizedStipend *int64
}

var skillAliases = map[string]string{
	"golang":     "go",
	"go":         "go",
	"postgres":   "postgresql",
	"postgresql": "postgresql",
	"psql":       "postgresql",
	"js":         "javascript",
	"javascript": "javascript",
	"ts":         "typescript",
	"typescript": "typescript",
	"k8s":        "kubernetes",
	"kubernetes": "kubernetes",
	"node":       "node.js",
	"nodejs":     "node.js",
	"node.js":    "node.js",
	"py":         "python",
	"python":     "python",
	"c++":        "c++",
	"cpp":        "c++",
}

var (
	reInternTitle = regexp.MustCompile(`(?i)\b(intern|internship|co-op|trainee)\b`)
	reFullTimeJD  = regexp.MustCompile(`(?i)\b(full[\s-]+time\s+(?:engineer|developer|role|position)|permanent\s+full[\s-]+time)\b`)
)

// Evaluate runs all 11 deterministic hard eligibility filters.
// Unknown conditions NEVER silently become PASS, and any FAIL produces FAIL overall.
func Evaluate(
	now time.Time,
	job domain.Job,
	profile domain.CandidateProfile,
	prefs domain.Preferences,
	facts []domain.CandidateFact,
) Result {
	academic := ParseAcademicEligibility(job.Title, job.Description)
	if len(job.EligibleAcademicYears) > 0 {
		academic.EligibleAcademicYears = mergeUniqueInts(job.EligibleAcademicYears, academic.EligibleAcademicYears)
	}
	if len(job.EligibleGraduationYears) > 0 {
		academic.EligibleGraduationYears = mergeUniqueInts(job.EligibleGraduationYears, academic.EligibleGraduationYears)
	}

	checks := make([]domain.RequirementCheck, 0, 11)

	// 1. publication_status
	checks = append(checks, evalPublicationStatus(job))
	// 2. deadline
	checks = append(checks, evalDeadline(now, job))
	// 3. job_type
	checks = append(checks, evalJobType(job))
	// 4. academic_year
	checks = append(checks, evalAcademicYear(job, profile, prefs, academic))
	// 5. graduation_year
	checks = append(checks, evalGraduationYear(job, profile, prefs, academic))
	// 6. degree
	checks = append(checks, evalDegree(job, profile, academic))
	// 7. work_mode
	checks = append(checks, EvaluateWorkMode(job, prefs))
	// 8. location
	checks = append(checks, EvaluateLocation(job, profile, prefs))
	// 9. min_stipend
	stipendEval := EvaluateStipend(job, prefs)
	checks = append(checks, domain.RequirementCheck{
		Rule:     "min_stipend",
		Outcome:  stipendEval.Outcome,
		Reason:   stipendEval.Reason,
		Evidence: stipendEval.Evidence,
	})
	// 10. experience_months
	checks = append(checks, evalExperienceMonths(job, facts))
	// 11. mandatory_skills
	checks = append(checks, evalMandatorySkills(job, profile, facts))

	overall := domain.EligibilityPass
	hasNeedsReview := false
	hasUnknown := false
	rejections := []string{}
	unknowns := []string{}

	for _, c := range checks {
		switch c.Outcome {
		case domain.EligibilityFail:
			overall = domain.EligibilityFail
			rejections = append(rejections, fmt.Sprintf("%s: %s", c.Rule, c.Reason))
		case domain.EligibilityNeedsReview:
			hasNeedsReview = true
			unknowns = append(unknowns, fmt.Sprintf("%s: %s", c.Rule, c.Reason))
		case domain.EligibilityUnknown:
			hasUnknown = true
			unknowns = append(unknowns, fmt.Sprintf("%s: %s", c.Rule, c.Reason))
		}
	}

	if overall != domain.EligibilityFail {
		if hasNeedsReview {
			overall = domain.EligibilityNeedsReview
		} else if hasUnknown {
			overall = domain.EligibilityUnknown
		}
	}

	return Result{
		Outcome:           overall,
		Checks:            checks,
		RejectionReasons:  rejections,
		UnknownConditions: unknowns,
		NormalizedStipend: stipendEval.MonthlyAmountInTarget,
	}
}

func evalPublicationStatus(job domain.Job) domain.RequirementCheck {
	switch job.PublicationStatus {
	case domain.PubStatusActive:
		return domain.RequirementCheck{Rule: "publication_status", Outcome: domain.EligibilityPass, Reason: "job posting is active"}
	case domain.PubStatusClosed, domain.PubStatusExpired, domain.PubStatusRemoved:
		return domain.RequirementCheck{
			Rule:    "publication_status",
			Outcome: domain.EligibilityFail,
			Reason:  fmt.Sprintf("job posting is %s", job.PublicationStatus),
		}
	default:
		return domain.RequirementCheck{Rule: "publication_status", Outcome: domain.EligibilityUnknown, Reason: "job publication status is unknown"}
	}
}

func evalDeadline(now time.Time, job domain.Job) domain.RequirementCheck {
	if job.Deadline == nil {
		return domain.RequirementCheck{Rule: "deadline", Outcome: domain.EligibilityPass, Reason: "no closed deadline specified"}
	}
	if job.Deadline.Before(now) {
		return domain.RequirementCheck{
			Rule:     "deadline",
			Outcome:  domain.EligibilityFail,
			Reason:   fmt.Sprintf("application deadline %s has passed", job.Deadline.Format(time.RFC3339)),
			Evidence: job.Deadline.Format(time.RFC3339),
		}
	}
	return domain.RequirementCheck{
		Rule:     "deadline",
		Outcome:  domain.EligibilityPass,
		Reason:   "application deadline has not passed",
		Evidence: job.Deadline.Format(time.RFC3339),
	}
}

func evalJobType(job domain.Job) domain.RequirementCheck {
	switch job.JobType {
	case domain.JobTypeInternship:
		return domain.RequirementCheck{Rule: "job_type", Outcome: domain.EligibilityPass, Reason: "posting is an internship"}
	case domain.JobTypeFullTime, domain.JobTypePartTime, domain.JobTypeContract:
		return domain.RequirementCheck{
			Rule:    "job_type",
			Outcome: domain.EligibilityFail,
			Reason:  fmt.Sprintf("job type %s is not an internship", job.JobType),
		}
	default:
		if reInternTitle.MatchString(job.Title) && !reFullTimeJD.MatchString(job.Title) {
			return domain.RequirementCheck{Rule: "job_type", Outcome: domain.EligibilityPass, Reason: "title indicates internship role"}
		}
		return domain.RequirementCheck{Rule: "job_type", Outcome: domain.EligibilityUnknown, Reason: "job type is unknown"}
	}
}

func evalAcademicYear(job domain.Job, profile domain.CandidateProfile, prefs domain.Preferences, sig AcademicSignals) domain.RequirementCheck {
	candYear := profile.CurrentAcademicYear
	if candYear <= 0 {
		candYear = prefs.CurrentAcademicYear
	}

	if sig.GraduateOnly {
		return domain.RequirementCheck{
			Rule:    "academic_year",
			Outcome: domain.EligibilityFail,
			Reason:  "posting is restricted to graduates/postgraduates",
		}
	}

	if len(sig.EligibleAcademicYears) > 0 {
		if containsInt(sig.EligibleAcademicYears, candYear) {
			return domain.RequirementCheck{
				Rule:     "academic_year",
				Outcome:  domain.EligibilityPass,
				Reason:   fmt.Sprintf("candidate academic year %d is eligible", candYear),
				Evidence: fmt.Sprintf("eligible_years=%v", sig.EligibleAcademicYears),
			}
		}
		return domain.RequirementCheck{
			Rule:     "academic_year",
			Outcome:  domain.EligibilityFail,
			Reason:   fmt.Sprintf("posting requires academic years %v; candidate is year %d", sig.EligibleAcademicYears, candYear),
			Evidence: fmt.Sprintf("eligible_years=%v", sig.EligibleAcademicYears),
		}
	}

	if sig.CurrentlyEnrolled {
		return domain.RequirementCheck{
			Rule:    "academic_year",
			Outcome: domain.EligibilityPass,
			Reason:  "posting accepts currently enrolled undergraduate students",
		}
	}

	if len(sig.EligibleGraduationYears) > 0 && containsInt(sig.EligibleGraduationYears, profile.ExpectedGraduationYear) {
		return domain.RequirementCheck{
			Rule:     "academic_year",
			Outcome:  domain.EligibilityPass,
			Reason:   fmt.Sprintf("posting graduation cohort %d matches candidate", profile.ExpectedGraduationYear),
			Evidence: fmt.Sprintf("grad_years=%v", sig.EligibleGraduationYears),
		}
	}

	return domain.RequirementCheck{
		Rule:    "academic_year",
		Outcome: domain.EligibilityUnknown,
		Reason:  "eligible academic year is not specified in posting",
	}
}

func evalGraduationYear(job domain.Job, profile domain.CandidateProfile, prefs domain.Preferences, sig AcademicSignals) domain.RequirementCheck {
	if sig.GraduateOnly {
		return domain.RequirementCheck{
			Rule:    "graduation_year",
			Outcome: domain.EligibilityFail,
			Reason:  "posting is restricted to graduates/postgraduates",
		}
	}

	if len(sig.EligibleGraduationYears) > 0 {
		if containsInt(sig.EligibleGraduationYears, profile.ExpectedGraduationYear) {
			return domain.RequirementCheck{
				Rule:     "graduation_year",
				Outcome:  domain.EligibilityPass,
				Reason:   fmt.Sprintf("candidate graduation year %d is eligible", profile.ExpectedGraduationYear),
				Evidence: fmt.Sprintf("eligible_grad_years=%v", sig.EligibleGraduationYears),
			}
		}
		return domain.RequirementCheck{
			Rule:     "graduation_year",
			Outcome:  domain.EligibilityFail,
			Reason:   fmt.Sprintf("posting requires graduation years %v; candidate expects %d", sig.EligibleGraduationYears, profile.ExpectedGraduationYear),
			Evidence: fmt.Sprintf("eligible_grad_years=%v", sig.EligibleGraduationYears),
		}
	}

	// If explicit academic year or currently-enrolled undergrad matched without a conflicting grad year, allow.
	candYear := profile.CurrentAcademicYear
	if candYear <= 0 {
		candYear = prefs.CurrentAcademicYear
	}
	if len(sig.EligibleAcademicYears) > 0 && containsInt(sig.EligibleAcademicYears, candYear) {
		return domain.RequirementCheck{
			Rule:    "graduation_year",
			Outcome: domain.EligibilityPass,
			Reason:  "graduation year aligned with matching academic year requirement",
		}
	}
	if sig.CurrentlyEnrolled {
		return domain.RequirementCheck{
			Rule:    "graduation_year",
			Outcome: domain.EligibilityPass,
			Reason:  "currently enrolled student requirement accepts candidate graduation cohort",
		}
	}

	return domain.RequirementCheck{
		Rule:    "graduation_year",
		Outcome: domain.EligibilityUnknown,
		Reason:  "eligible graduation year is not specified in posting",
	}
}

func evalDegree(job domain.Job, profile domain.CandidateProfile, sig AcademicSignals) domain.RequirementCheck {
	if sig.GraduateOnly {
		return domain.RequirementCheck{
			Rule:    "degree",
			Outcome: domain.EligibilityFail,
			Reason:  "posting requires completed bachelor's or graduate (Master's/PhD) degree",
		}
	}
	if sig.UnrelatedDegreeOnly {
		return domain.RequirementCheck{
			Rule:    "degree",
			Outcome: domain.EligibilityFail,
			Reason:  "posting requires a non-engineering/non-CS degree",
		}
	}
	if sig.UndergradExplicit || sig.CurrentlyEnrolled {
		return domain.RequirementCheck{
			Rule:     "degree",
			Outcome:  domain.EligibilityPass,
			Reason:   fmt.Sprintf("candidate degree (%s %s) matches undergraduate/engineering eligibility", profile.Degree, profile.Major),
			Evidence: strings.Join(sig.DetectedDegreeTerms, ", "),
		}
	}
	if len(sig.EligibleAcademicYears) > 0 || len(sig.EligibleGraduationYears) > 0 {
		return domain.RequirementCheck{
			Rule:    "degree",
			Outcome: domain.EligibilityPass,
			Reason:  "undergraduate student cohort specified without conflicting degree restriction",
		}
	}
	return domain.RequirementCheck{
		Rule:    "degree",
		Outcome: domain.EligibilityUnknown,
		Reason:  "degree requirement is not specified in posting",
	}
}

func evalExperienceMonths(job domain.Job, facts []domain.CandidateFact) domain.RequirementCheck {
	reqMonths := job.RequiredExperienceMonths
	if reqMonths == nil {
		reqMonths = ParseRequiredExperienceMonths(job.Title, job.Description)
	}
	if reqMonths == nil || *reqMonths == 0 {
		return domain.RequirementCheck{
			Rule:    "experience_months",
			Outcome: domain.EligibilityPass,
			Reason:  "no prior work experience required",
		}
	}

	candMonths := candidateExperienceMonths(facts)
	if candMonths >= *reqMonths {
		return domain.RequirementCheck{
			Rule:     "experience_months",
			Outcome:  domain.EligibilityPass,
			Reason:   fmt.Sprintf("candidate experience (%d months) meets requirement (%d months)", candMonths, *reqMonths),
			Evidence: fmt.Sprintf("required_months=%d candidate_months=%d", *reqMonths, candMonths),
		}
	}

	return domain.RequirementCheck{
		Rule:     "experience_months",
		Outcome:  domain.EligibilityFail,
		Reason:   fmt.Sprintf("posting requires %d months experience; candidate has %d verified months", *reqMonths, candMonths),
		Evidence: fmt.Sprintf("required_months=%d candidate_months=%d", *reqMonths, candMonths),
	}
}

func evalMandatorySkills(job domain.Job, profile domain.CandidateProfile, facts []domain.CandidateFact) domain.RequirementCheck {
	if len(job.RequiredSkills) == 0 {
		return domain.RequirementCheck{
			Rule:    "mandatory_skills",
			Outcome: domain.EligibilityPass,
			Reason:  "no mandatory technical skills specified",
		}
	}

	candSkills := collectCandidateSkillSet(profile, facts)
	matched := 0
	missing := []string{}
	for _, req := range job.RequiredSkills {
		if HasSkillMatch(candSkills, req) {
			matched++
		} else {
			missing = append(missing, req)
		}
	}

	if matched == len(job.RequiredSkills) {
		return domain.RequirementCheck{
			Rule:     "mandatory_skills",
			Outcome:  domain.EligibilityPass,
			Reason:   "candidate possesses all mandatory skills",
			Evidence: fmt.Sprintf("matched=%d/%d", matched, len(job.RequiredSkills)),
		}
	}
	if matched*2 < len(job.RequiredSkills) {
		return domain.RequirementCheck{
			Rule:     "mandatory_skills",
			Outcome:  domain.EligibilityFail,
			Reason:   fmt.Sprintf("candidate missing majority of mandatory skills: %s", strings.Join(missing, ", ")),
			Evidence: fmt.Sprintf("matched=%d/%d", matched, len(job.RequiredSkills)),
		}
	}
	return domain.RequirementCheck{
		Rule:     "mandatory_skills",
		Outcome:  domain.EligibilityNeedsReview,
		Reason:   fmt.Sprintf("candidate missing some mandatory skills: %s", strings.Join(missing, ", ")),
		Evidence: fmt.Sprintf("matched=%d/%d", matched, len(job.RequiredSkills)),
	}
}

// NormalizeSkill normalizes skill strings using canonical aliases.
func NormalizeSkill(skill string) string {
	s := strings.ToLower(strings.TrimSpace(skill))
	if alias, ok := skillAliases[s]; ok {
		return alias
	}
	return s
}

// HasSkillMatch checks if targetSkill is present in candidateSkillSet without false-positive substring hits.
func HasSkillMatch(candidateSkillSet map[string]bool, targetSkill string) bool {
	norm := NormalizeSkill(targetSkill)
	if norm == "" {
		return false
	}
	return candidateSkillSet[norm]
}

func collectCandidateSkillSet(profile domain.CandidateProfile, facts []domain.CandidateFact) map[string]bool {
	set := make(map[string]bool)
	for _, s := range profile.Skills {
		if n := NormalizeSkill(s); n != "" {
			set[n] = true
		}
	}
	for _, f := range facts {
		if f.VerificationStatus == domain.FactDisputed {
			continue
		}
		if f.Category == domain.FactSkill || f.Category == domain.FactTechnicalExperience {
			if n := NormalizeSkill(f.FactKey); n != "" {
				set[n] = true
			}
		}
	}
	return set
}

func candidateExperienceMonths(facts []domain.CandidateFact) int {
	total := 0
	for _, f := range facts {
		if f.Category != domain.FactEmployment || f.VerificationStatus == domain.FactDisputed {
			continue
		}
		if len(f.Metadata) > 0 {
			var meta struct {
				Months int `json:"months"`
			}
			if err := json.Unmarshal(f.Metadata, &meta); err == nil && meta.Months > 0 {
				total += meta.Months
				continue
			}
		}
		if f.VerificationStatus == domain.FactVerified {
			total += 2
		}
	}
	return total
}

func containsInt(list []int, target int) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func mergeUniqueInts(a, b []int) []int {
	seen := make(map[int]bool)
	out := make([]int, 0, len(a)+len(b))
	for _, v := range a {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	for _, v := range b {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
