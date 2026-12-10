package answers

import (
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/preparation/candidate"
	"github.com/google/uuid"
)

// QuestionInput describes an application form field or question to classify and resolve.
type QuestionInput struct {
	Key       string `json:"question_key"`
	Text      string `json:"question_text"`
	Required  bool   `json:"required"`
	FieldType string `json:"field_type,omitempty"`
}

var sensitiveKeywords = []string{
	"gender", "race", "ethnicity", "hispanic", "latino", "veteran", "disability",
	"sexual orientation", "pronouns", "religion", "marital status", "date of birth",
	"birth date", "dob", "age", "ssn", "social security", "aadhaar", "pan card",
	"passport", "national id", "salary expectation", "current salary", "previous salary",
	"desired compensation", "equal opportunity", "eeo", "demographic",
}

var legalKeywords = []string{
	"work authorization", "authorized to work", "visa", "sponsorship", "citizenship",
	"background check", "criminal", "felony", "conviction", "nda", "non-compete",
	"noncompete", "terms and conditions", "privacy policy", "consent", "certify",
	"acknowledge", "declaration", "legally eligible", "18 years",
}

var manualKeywords = []string{
	"video", "loom", "recording", "availability", "schedule", "calendly", "upload",
	"signature", "draw", "captcha", "portfolio walkthrough",
}

var employmentKeywords = []string{
	"prior employer", "previous employer", "current employer", "current company",
	"previous company", "work experience", "employment history", "previous job",
	"past internship", "prior internship", "years of experience", "years experience",
	"manager", "notice period",
}

var openEndedDraftKeywords = []string{
	"why ", "interest", "motivat", "tell us about", "describe a project",
	"favorite project", "challenge", "why this company", "why us", "cover letter",
	"what excites you", "anything else",
}

// IsEmploymentQuestion detects questions asking about prior employment or work history.
func IsEmploymentQuestion(q QuestionInput) bool {
	combined := strings.ToLower(q.Key + " " + q.Text)
	for _, kw := range employmentKeywords {
		if strings.Contains(combined, kw) {
			return true
		}
	}
	return false
}

// ResolveQuestion deterministically classifies a form question and resolves grounded
// values from CandidateProfile, verified CandidateFacts, or human-approved answer bank entries.
// It NEVER infers voluntary demographics or fabricates missing employment/experience.
func ResolveQuestion(candidateID uuid.UUID, q QuestionInput, grounding candidate.GroundingBundle, bank []domain.ApplicationAnswer, now time.Time) (domain.ApplicationAnswer, string) {
	now = now.UTC()
	key := strings.TrimSpace(q.Key)
	if key == "" {
		key = normalizeKey(q.Text)
	}
	combined := strings.ToLower(key + " " + q.Text)

	base := domain.ApplicationAnswer{
		ID:                uuid.New(),
		CandidateID:       candidateID,
		QuestionKey:       key,
		QuestionText:      q.Text,
		SupportingFactIDs: []uuid.UUID{},
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	// 1. SENSITIVE (EEO / demographics / PII / compensation expectations) -> never infer
	for _, kw := range sensitiveKeywords {
		if strings.Contains(combined, kw) {
			base.Classification = domain.ClassSensitive
			base.Source = "policy_classifier"
			base.Confidence = 1.0
			return base, "sensitive/demographic/compensation field requires human input"
		}
	}

	// 2. LEGAL (work auth, sponsorship, declarations, background checks) -> never auto-submit
	for _, kw := range legalKeywords {
		if strings.Contains(combined, kw) {
			base.Classification = domain.ClassLegal
			base.Source = "policy_classifier"
			base.Confidence = 1.0
			return base, "legal/authorization declaration requires human review"
		}
	}

	// 3. MANUAL (video, interactive calendar, custom file upload)
	if strings.EqualFold(q.FieldType, "file") && !strings.Contains(combined, "resume") && !strings.Contains(combined, "cv") {
		base.Classification = domain.ClassManual
		base.Source = "policy_classifier"
		base.Confidence = 1.0
		return base, "custom file upload requires manual action"
	}
	for _, kw := range manualKeywords {
		if strings.Contains(combined, kw) {
			base.Classification = domain.ClassManual
			base.Source = "policy_classifier"
			base.Confidence = 1.0
			return base, "interactive/manual prompt requires human action"
		}
	}

	// 4. Employment / experience questions MUST be grounded in verified FactEmployment facts
	if IsEmploymentQuestion(q) {
		if !grounding.HasVerifiedCategory(domain.FactEmployment) {
			base.Classification = domain.ClassUnknown
			base.Source = "policy_refusal"
			base.Confidence = 1.0
			return base, "no verified employment history; refusing to fabricate experience"
		}
		// Ground directly in verified employment facts
		var vals []string
		var factIDs []uuid.UUID
		for _, f := range grounding.ByCategory[domain.FactEmployment] {
			vals = append(vals, f.FactValue)
			factIDs = append(factIDs, f.ID)
		}
		txt := strings.Join(vals, "; ")
		base.AnswerText = &txt
		base.Classification = domain.ClassDraft // Require review on freeform employment summary unless bank-approved
		base.SupportingFactIDs = factIDs
		base.Source = "candidate_facts"
		base.Confidence = 0.9
		return base, "grounded in verified employment facts"
	}

	// 5. GPA / CGPA questions require verified education fact
	if strings.Contains(combined, "gpa") || strings.Contains(combined, "cgpa") {
		if val, factIDs, ok := grounding.LookupPersonalValue("gpa"); ok {
			base.AnswerText = &val
			base.Classification = domain.ClassKnown
			base.SupportingFactIDs = factIDs
			base.Source = "candidate_facts"
			base.Confidence = 1.0
			base.HumanApproved = true
			base.ApprovedAt = &now
			return base, "resolved from verified GPA fact"
		}
		base.Classification = domain.ClassUnknown
		base.Source = "policy_refusal"
		base.Confidence = 1.0
		return base, "GPA/CGPA not present in verified facts"
	}

	// 6. Standard KNOWN personal/academic profile fields
	if val, factIDs, ok := lookupStandardField(combined, key, grounding); ok {
		base.AnswerText = &val
		base.Classification = domain.ClassKnown
		if factIDs != nil {
			base.SupportingFactIDs = factIDs
		}
		base.Source = "candidate_facts"
		base.Confidence = 1.0
		base.HumanApproved = true
		base.ApprovedAt = &now
		return base, "resolved from verified candidate profile/facts"
	}

	// 7. Reusable APPROVED answer bank entries
	for _, b := range bank {
		if !b.IsBankEntry || !b.HumanApproved || b.Classification != domain.ClassApproved || b.AnswerText == nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(b.QuestionKey), key) ||
			(q.Text != "" && strings.EqualFold(strings.TrimSpace(b.QuestionText), strings.TrimSpace(q.Text))) {
			txt := *b.AnswerText
			base.AnswerText = &txt
			base.Classification = domain.ClassApproved
			base.SupportingFactIDs = append([]uuid.UUID(nil), b.SupportingFactIDs...)
			base.Source = "answer_bank"
			base.Confidence = 1.0
			base.HumanApproved = true
			base.ApprovedAt = b.ApprovedAt
			return base, "matched approved answer bank entry"
		}
	}

	// 8. Verified answer_bank facts in CandidateFacts
	for _, f := range grounding.ByCategory[domain.FactAnswerBank] {
		if strings.EqualFold(strings.TrimSpace(f.FactKey), key) {
			txt := f.FactValue
			base.AnswerText = &txt
			base.Classification = domain.ClassApproved
			base.SupportingFactIDs = []uuid.UUID{f.ID}
			base.Source = "candidate_facts"
			base.Confidence = 1.0
			base.HumanApproved = true
			base.ApprovedAt = &now
			return base, "matched verified answer_bank fact"
		}
	}

	// 9. Open-ended motivation/project question eligible for grounded DRAFT generation
	for _, kw := range openEndedDraftKeywords {
		if strings.Contains(combined, kw) {
			base.Classification = domain.ClassDraft
			base.Source = "draft_pending"
			base.Confidence = 0.0
			return base, "open-ended question requires grounded draft and review"
		}
	}

	// 10. Default safe fallback: UNKNOWN (never guess or auto-proceed)
	base.Classification = domain.ClassUnknown
	base.Source = "policy_classifier"
	base.Confidence = 1.0
	return base, "unrecognized question; requires human input"
}

func lookupStandardField(combined, key string, g candidate.GroundingBundle) (string, []uuid.UUID, bool) {
	fieldAliases := []struct {
		canonical string
		aliases   []string
	}{
		{"full_name", []string{"full_name", "full name", "candidate name", "your name"}},
		{"email", []string{"email", "e-mail"}},
		{"phone", []string{"phone", "mobile", "telephone"}},
		{"location", []string{"location", "city", "current city"}},
		{"university", []string{"university", "college", "school", "institution"}},
		{"degree", []string{"degree"}},
		{"major", []string{"major", "discipline", "branch", "field of study"}},
		{"graduation_year", []string{"graduation_year", "graduation year", "expected graduation", "grad year"}},
		{"linkedin_url", []string{"linkedin"}},
		{"github_url", []string{"github"}},
		{"portfolio_url", []string{"portfolio", "personal website", "website url"}},
	}

	if v, ids, ok := g.LookupPersonalValue(key); ok {
		return v, ids, true
	}
	for _, fa := range fieldAliases {
		for _, alias := range fa.aliases {
			if strings.Contains(combined, alias) {
				return g.LookupPersonalValue(fa.canonical)
			}
		}
	}
	return "", nil, false
}

func normalizeKey(text string) string {
	lower := strings.ToLower(strings.TrimSpace(text))
	var b strings.Builder
	lastUnderscore := false
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastUnderscore = false
		default:
			if !lastUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				lastUnderscore = true
			}
		}
	}
	return strings.Trim(b.String(), "_")
}
