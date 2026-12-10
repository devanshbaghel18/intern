package scoring

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/evaluation/eligibility"
	"github.com/devansh/internpilot/internal/evaluation/llm"
)

// ScoreResult captures the reproducible 0-100 match score breakdown and explainability lists.
type ScoreResult struct {
	TotalScore         int
	Breakdown          domain.ScoreBreakdown
	MatchedSkills      []string
	MissingSkills      []string
	CandidateStrengths []string
	Priority           domain.Priority
}

var proficiencyWeights = map[domain.SkillProficiency]float64{
	domain.ProficiencyProfessionalExperience: 1.00,
	domain.ProficiencyStrongWorkingKnowledge: 0.90,
	domain.ProficiencyUsedInProject:          0.75,
	domain.ProficiencyFamiliar:               0.55,
	domain.ProficiencyCurrentlyLearning:      0.35,
}

var tokenRegex = regexp.MustCompile(`[a-z0-9][a-z0-9+#._-]*`)

// ComputeScore calculates a deterministic 0-100 score across the 5 domain categories:
// technical_skills (30) + responsibility (25) + education_experience (20) + preferred_role (15) + company_preference (10).
func ComputeScore(
	job domain.Job,
	company *domain.Company,
	profile domain.CandidateProfile,
	prefs domain.Preferences,
	facts []domain.CandidateFact,
	eligOutcome domain.EligibilityOutcome,
	extracted *llm.ExtractedJobData,
) ScoreResult {
	techScore, matchedSkills, missingSkills, strengths := scoreTechnicalSkills(job, profile, facts, extracted)
	respScore := scoreResponsibilities(job, profile, facts, extracted)
	eduScore := scoreEducationAndExperience(job, profile, facts, eligOutcome)
	roleScore := scorePreferredRole(job, prefs, extracted)
	compScore := scoreCompanyPreference(company, prefs)

	breakdown := domain.ScoreBreakdown{
		TechnicalSkills:     clampInt(techScore, 0, 30),
		Responsibility:      clampInt(respScore, 0, 25),
		EducationExperience: clampInt(eduScore, 0, 20),
		PreferredRole:       clampInt(roleScore, 0, 15),
		CompanyPreference:   clampInt(compScore, 0, 10),
	}
	total := breakdown.TechnicalSkills +
		breakdown.Responsibility +
		breakdown.EducationExperience +
		breakdown.PreferredRole +
		breakdown.CompanyPreference

	priority := ComputePriority(eligOutcome, total, prefs.MinRelevanceScore)

	return ScoreResult{
		TotalScore:         clampInt(total, 0, 100),
		Breakdown:          breakdown,
		MatchedSkills:      matchedSkills,
		MissingSkills:      missingSkills,
		CandidateStrengths: strengths,
		Priority:           priority,
	}
}

// ComputePriority enforces that hard eligibility failure ALWAYS yields PriorityExcluded regardless of score.
func ComputePriority(outcome domain.EligibilityOutcome, matchScore int, minRelevanceScore int) domain.Priority {
	if outcome == domain.EligibilityFail {
		return domain.PriorityExcluded
	}
	highThreshold := 75
	if minRelevanceScore > highThreshold {
		highThreshold = minRelevanceScore
	}
	if outcome != domain.EligibilityPass {
		if matchScore >= minRelevanceScore {
			return domain.PriorityMedium
		}
		return domain.PriorityLow
	}
	if matchScore >= highThreshold {
		return domain.PriorityHigh
	}
	if matchScore >= minRelevanceScore {
		return domain.PriorityMedium
	}
	return domain.PriorityLow
}

func scoreTechnicalSkills(
	job domain.Job,
	profile domain.CandidateProfile,
	facts []domain.CandidateFact,
	extracted *llm.ExtractedJobData,
) (int, []string, []string, []string) {
	candWeights := make(map[string]float64)
	for _, s := range profile.Skills {
		n := eligibility.NormalizeSkill(s)
		if n != "" {
			candWeights[n] = 0.70
		}
	}
	for _, f := range facts {
		if f.VerificationStatus == domain.FactDisputed {
			continue
		}
		if f.Category != domain.FactSkill && f.Category != domain.FactTechnicalExperience {
			continue
		}
		n := eligibility.NormalizeSkill(f.FactKey)
		if n == "" {
			continue
		}
		w := 0.70
		if f.Proficiency != nil {
			if pw, ok := proficiencyWeights[*f.Proficiency]; ok {
				w = pw
			}
		}
		if f.VerificationStatus == domain.FactUnverified {
			w *= 0.50
		}
		if w > candWeights[n] {
			candWeights[n] = w
		}
	}

	reqSkills := mergeUniqueNormalized(job.RequiredSkills, nil)
	prefSkills := mergeUniqueNormalized(job.PreferredSkills, nil)
	if len(reqSkills) == 0 && extracted != nil && len(extracted.RequiredSkills) > 0 {
		reqSkills = mergeUniqueNormalized(extracted.RequiredSkills, nil)
	}
	if len(prefSkills) == 0 && extracted != nil && len(extracted.PreferredSkills) > 0 {
		prefSkills = mergeUniqueNormalized(extracted.PreferredSkills, reqSkills)
	}

	matched := []string{}
	missing := []string{}
	strengths := []string{}

	var reqPoints, prefPoints float64
	if len(reqSkills) == 0 && len(prefSkills) == 0 {
		// Fallback: boundary-safe token matching of candidate skills inside title+description.
		jdTokens := tokenizeSet(job.Title + " " + job.Description)
		hits := 0
		for skill, w := range candWeights {
			if jdTokens[skill] {
				hits++
				matched = append(matched, skill)
				reqPoints += w
			}
		}
		sort.Strings(matched)
		if hits == 0 {
			return 0, matched, missing, strengths
		}
		// Cap fallback without explicit job skill list at 18/30.
		score := int(math.Round(math.Min(18.0, reqPoints*6.0)))
		return score, matched, missing, strengths
	}

	reqWeightPool := 22.0
	prefWeightPool := 8.0
	if len(prefSkills) == 0 {
		reqWeightPool = 30.0
		prefWeightPool = 0
	} else if len(reqSkills) == 0 {
		reqWeightPool = 0
		prefWeightPool = 30.0
	}

	if len(reqSkills) > 0 {
		var sum float64
		for _, rs := range reqSkills {
			norm := eligibility.NormalizeSkill(rs)
			if w, ok := candWeights[norm]; ok && w > 0 {
				sum += w
				matched = append(matched, rs)
				if w >= 0.75 {
					strengths = append(strengths, fmt.Sprintf("Strong proficiency in required skill %s", rs))
				}
			} else {
				missing = append(missing, rs)
			}
		}
		reqPoints = (sum / float64(len(reqSkills))) * reqWeightPool
	}

	if len(prefSkills) > 0 {
		var sum float64
		for _, ps := range prefSkills {
			norm := eligibility.NormalizeSkill(ps)
			if w, ok := candWeights[norm]; ok && w > 0 {
				sum += w
				matched = append(matched, ps)
			}
		}
		prefPoints = (sum / float64(len(prefSkills))) * prefWeightPool
	}

	total := int(math.Round(reqPoints + prefPoints))
	return clampInt(total, 0, 30), matched, missing, strengths
}

func scoreResponsibilities(
	job domain.Job,
	profile domain.CandidateProfile,
	facts []domain.CandidateFact,
	extracted *llm.ExtractedJobData,
) int {
	jdText := job.Title + " " + job.Description
	if extracted != nil && len(extracted.Responsibilities) > 0 {
		jdText += " " + strings.Join(extracted.Responsibilities, " ")
	}
	jdTokens := tokenizeSet(jdText)
	if len(jdTokens) == 0 {
		return 0
	}

	candParts := append([]string{}, profile.TechnicalInterests...)
	if profile.Summary != nil {
		candParts = append(candParts, *profile.Summary)
	}
	for _, f := range facts {
		if f.VerificationStatus == domain.FactDisputed {
			continue
		}
		if f.Category == domain.FactProject || f.Category == domain.FactTechnicalExperience || f.Category == domain.FactEmployment {
			candParts = append(candParts, f.FactKey, f.FactValue)
		}
	}
	candTokens := tokenizeSet(strings.Join(candParts, " "))
	if len(candTokens) == 0 {
		return 8 // Baseline neutral when candidate hasn't added narrative facts yet
	}

	candMeaningful := 0
	overlap := 0
	for tok := range candTokens {
		if len(tok) < 3 {
			continue
		}
		candMeaningful++
		if jdTokens[tok] {
			overlap++
		}
	}
	if candMeaningful == 0 {
		return 8
	}

	denom := math.Min(5.0, float64(candMeaningful))
	ratio := math.Min(1.0, float64(overlap)/denom)
	return int(math.Round(ratio * 25.0))
}

func scoreEducationAndExperience(
	job domain.Job,
	profile domain.CandidateProfile,
	facts []domain.CandidateFact,
	eligOutcome domain.EligibilityOutcome,
) int {
	score := 0
	if eligOutcome == domain.EligibilityPass {
		score += 12
	} else if eligOutcome == domain.EligibilityNeedsReview || eligOutcome == domain.EligibilityUnknown {
		score += 6
	}

	jdLower := strings.ToLower(job.Title + " " + job.Description)
	majorLower := strings.ToLower(profile.Major)
	if strings.Contains(jdLower, "computer science") || strings.Contains(jdLower, "cse") ||
		strings.Contains(jdLower, "software") || strings.Contains(jdLower, "engineering") ||
		(majorLower != "" && strings.Contains(jdLower, majorLower)) {
		score += 4
	}

	if job.RequiredExperienceMonths == nil || *job.RequiredExperienceMonths == 0 {
		score += 4
	} else {
		hasProjectOrExp := false
		for _, f := range facts {
			if (f.Category == domain.FactEmployment || f.Category == domain.FactProject) && f.VerificationStatus != domain.FactDisputed {
				hasProjectOrExp = true
				break
			}
		}
		if hasProjectOrExp {
			score += 4
		}
	}

	return clampInt(score, 0, 20)
}

func scorePreferredRole(job domain.Job, prefs domain.Preferences, extracted *llm.ExtractedJobData) int {
	if len(prefs.PreferredRoles) == 0 {
		return 10
	}

	roleTexts := []string{job.Title}
	if job.NormalizedRoleCategory != nil {
		roleTexts = append(roleTexts, *job.NormalizedRoleCategory)
	}
	if extracted != nil && extracted.RoleSummary != "" {
		roleTexts = append(roleTexts, extracted.RoleSummary)
	}
	jobTokens := tokenizeSet(strings.Join(roleTexts, " "))
	titleLower := strings.ToLower(job.Title)

	bestRatio := 0.0
	for _, pref := range prefs.PreferredRoles {
		prefLower := strings.ToLower(strings.TrimSpace(pref))
		if prefLower == "" {
			continue
		}
		if strings.Contains(titleLower, prefLower) {
			bestRatio = 1.0
			break
		}
		pTokens := tokenizeMeaningful(prefLower)
		if len(pTokens) == 0 {
			continue
		}
		hits := 0
		for _, pt := range pTokens {
			if jobTokens[pt] {
				hits++
			}
		}
		ratio := float64(hits) / float64(len(pTokens))
		if ratio > bestRatio {
			bestRatio = ratio
		}
	}
	return int(math.Round(bestRatio * 15.0))
}

func scoreCompanyPreference(company *domain.Company, prefs domain.Preferences) int {
	if company == nil {
		return 5
	}
	if len(prefs.PreferredCompanyTiers) == 0 {
		return 7
	}
	for _, tier := range prefs.PreferredCompanyTiers {
		if tier == company.CompanyTier {
			return 10
		}
	}
	return 2
}

var stopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "that": true, "this": true,
	"from": true, "into": true, "will": true, "have": true, "your": true, "our": true,
	"are": true, "you": true, "work": true, "team": true, "role": true, "intern": true,
	"internship": true, "looking": true, "strong": true, "good": true,
}

func tokenizeSet(text string) map[string]bool {
	set := make(map[string]bool)
	for _, tok := range tokenRegex.FindAllString(strings.ToLower(text), -1) {
		if stopWords[tok] {
			continue
		}
		norm := eligibility.NormalizeSkill(tok)
		set[tok] = true
		if norm != "" {
			set[norm] = true
		}
	}
	return set
}

func tokenizeMeaningful(text string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, tok := range tokenRegex.FindAllString(strings.ToLower(text), -1) {
		if stopWords[tok] || len(tok) < 2 || seen[tok] {
			continue
		}
		seen[tok] = true
		out = append(out, tok)
	}
	return out
}

func mergeUniqueNormalized(skills []string, exclude []string) []string {
	excl := make(map[string]bool, len(exclude))
	for _, e := range exclude {
		excl[eligibility.NormalizeSkill(e)] = true
	}
	seen := make(map[string]bool, len(skills))
	var out []string
	for _, s := range skills {
		trimmed := strings.TrimSpace(s)
		norm := eligibility.NormalizeSkill(trimmed)
		if norm == "" || seen[norm] || excl[norm] {
			continue
		}
		seen[norm] = true
		out = append(out, trimmed)
	}
	return out
}

func clampInt(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}
