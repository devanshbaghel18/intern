package generation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/devansh/internpilot/internal/platform"
	"github.com/devansh/internpilot/internal/preparation/answers"
	"github.com/devansh/internpilot/internal/preparation/candidate"
	"github.com/devansh/internpilot/prompts"
	"github.com/google/uuid"
)

// TailoringOutput captures grounded resume emphasis recommendations and provenance.
type TailoringOutput struct {
	EmphasizedSkills    []string    `json:"emphasized_skills"`
	HighlightedProjects []string    `json:"highlighted_projects"`
	SupportingFactIDs   []uuid.UUID `json:"supporting_fact_ids"`
	Uncertainties       []string    `json:"uncertainties"`
	ModelVersion        string      `json:"model_version"`
	PromptVersion       string      `json:"prompt_version"`
}

// CoverLetterOutput captures a grounded cover letter and its provenance.
type CoverLetterOutput struct {
	CoverLetter       string      `json:"cover_letter"`
	SupportingFactIDs []uuid.UUID `json:"supporting_fact_ids"`
	Uncertainties     []string    `json:"uncertainties"`
	Confidence        float64     `json:"confidence"`
	ModelVersion      string      `json:"model_version"`
	PromptVersion     string      `json:"prompt_version"`
}

// Generator produces grounded tailoring notes, cover letters, and draft answers using
// version-controlled prompts and strict JSON schemas, never fabricating experience.
type Generator struct {
	llm   domain.LLMClient
	nowFn func() time.Time
}

// NewGenerator constructs a Generator. llm may be nil for deterministic grounded fallback mode.
func NewGenerator(llm domain.LLMClient) *Generator {
	return &Generator{
		llm:   llm,
		nowFn: time.Now,
	}
}

// GenerateTailoring produces resume tailoring notes strictly grounded in verified candidate facts.
func (g *Generator) GenerateTailoring(ctx context.Context, job domain.Job, grounding candidate.GroundingBundle, selectedResume *domain.ResumeVersion) (TailoringOutput, error) {
	tmpl, err := prompts.Load("resume_tailoring")
	if err != nil {
		return TailoringOutput{}, err
	}

	if g.llm == nil {
		return fallbackTailoring(job, grounding, tmpl.Version), nil
	}

	var userSB strings.Builder
	userSB.WriteString(grounding.FormatVerifiedFactsForPrompt())
	if selectedResume != nil {
		userSB.WriteString(fmt.Sprintf("\nSelected Resume: %s (specialization=%s)\n", selectedResume.Name, selectedResume.Specialization))
	}
	userSB.WriteString("\nJob Title: " + job.Title + "\n")
	userSB.WriteString("Company: " + job.CompanyName + "\n")
	userSB.WriteString(platform.WrapUntrustedInput("untrusted_job_description", job.Description))

	raw, err := g.llm.GenerateJSON(ctx, tmpl.System, userSB.String(), tmpl.Schema)
	if err != nil {
		return fallbackTailoring(job, grounding, tmpl.Version), nil
	}

	var parsed struct {
		EmphasizedSkills    []string `json:"emphasized_skills"`
		HighlightedProjects []string `json:"highlighted_projects"`
		SupportingFactIDs   []string `json:"supporting_fact_ids"`
		Uncertainties       []string `json:"uncertainties"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return fallbackTailoring(job, grounding, tmpl.Version), nil
	}

	return TailoringOutput{
		EmphasizedSkills:    nonNilStrings(parsed.EmphasizedSkills),
		HighlightedProjects: nonNilStrings(parsed.HighlightedProjects),
		SupportingFactIDs:   grounding.FilterValidFactIDs(parsed.SupportingFactIDs),
		Uncertainties:       nonNilStrings(parsed.Uncertainties),
		ModelVersion:        g.llm.ModelVersion(),
		PromptVersion:       tmpl.Version,
	}, nil
}

// GenerateCoverLetter drafts a concise, factual cover letter grounded in verified facts.
func (g *Generator) GenerateCoverLetter(ctx context.Context, job domain.Job, grounding candidate.GroundingBundle, selectedResume *domain.ResumeVersion) (CoverLetterOutput, error) {
	tmpl, err := prompts.Load("cover_letter_generation")
	if err != nil {
		return CoverLetterOutput{}, err
	}

	if g.llm == nil {
		return fallbackCoverLetter(job, grounding, tmpl.Version), nil
	}

	var userSB strings.Builder
	userSB.WriteString(grounding.FormatVerifiedFactsForPrompt())
	if selectedResume != nil {
		userSB.WriteString(fmt.Sprintf("\nSelected Resume: %s (%s)\n", selectedResume.Name, selectedResume.Specialization))
	}
	userSB.WriteString("\nTarget Company: " + job.CompanyName + "\n")
	userSB.WriteString("Target Role: " + job.Title + "\n")
	userSB.WriteString(platform.WrapUntrustedInput("untrusted_job_description", job.Description))

	raw, err := g.llm.GenerateJSON(ctx, tmpl.System, userSB.String(), tmpl.Schema)
	if err != nil {
		return fallbackCoverLetter(job, grounding, tmpl.Version), nil
	}

	var parsed struct {
		CoverLetter       string   `json:"cover_letter"`
		SupportingFactIDs []string `json:"supporting_fact_ids"`
		Uncertainties     []string `json:"uncertainties"`
		Confidence        float64  `json:"confidence"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || strings.TrimSpace(parsed.CoverLetter) == "" {
		return fallbackCoverLetter(job, grounding, tmpl.Version), nil
	}

	validIDs := grounding.FilterValidFactIDs(parsed.SupportingFactIDs)
	return CoverLetterOutput{
		CoverLetter:       strings.TrimSpace(parsed.CoverLetter),
		SupportingFactIDs: validIDs,
		Uncertainties:     nonNilStrings(parsed.Uncertainties),
		Confidence:        parsed.Confidence,
		ModelVersion:      g.llm.ModelVersion(),
		PromptVersion:     tmpl.Version,
	}, nil
}

// DraftAnswer attempts to draft an open-ended answer strictly from verified candidate facts.
// If required facts (e.g., employment history) are absent, it refuses without hallucination and returns ClassUnknown.
func (g *Generator) DraftAnswer(ctx context.Context, job domain.Job, grounding candidate.GroundingBundle, q answers.QuestionInput, base domain.ApplicationAnswer) domain.ApplicationAnswer {
	now := g.nowFn().UTC()
	if base.Classification != domain.ClassDraft {
		return base
	}
	// Never call LLM to fabricate employment when no verified employment facts exist
	if answers.IsEmploymentQuestion(q) && !grounding.HasVerifiedCategory(domain.FactEmployment) {
		base.Classification = domain.ClassUnknown
		base.AnswerText = nil
		base.Source = "policy_refusal"
		base.UpdatedAt = now
		return base
	}

	if g.llm == nil || len(grounding.VerifiedFacts) == 0 {
		if len(grounding.VerifiedFacts) == 0 && (grounding.Profile == nil || len(grounding.Profile.Skills) == 0) {
			base.Classification = domain.ClassUnknown
			base.AnswerText = nil
			base.Source = "policy_refusal"
			return base
		}
		draft := fallbackDraftAnswer(job, grounding)
		base.AnswerText = &draft
		base.Classification = domain.ClassDraft
		base.Source = "grounded_template"
		base.Confidence = 0.65
		base.HumanApproved = false
		base.UpdatedAt = now
		return base
	}

	tmpl, err := prompts.Load("answer_generation")
	if err != nil {
		base.Classification = domain.ClassUnknown
		base.AnswerText = nil
		return base
	}

	var userSB strings.Builder
	userSB.WriteString(grounding.FormatVerifiedFactsForPrompt())
	userSB.WriteString(fmt.Sprintf("\nApplication Question (key=%q): %s\n", q.Key, q.Text))
	userSB.WriteString("Target Company: " + job.CompanyName + "\nTarget Role: " + job.Title + "\n")
	userSB.WriteString(platform.WrapUntrustedInput("untrusted_job_description", job.Description))

	raw, err := g.llm.GenerateJSON(ctx, tmpl.System, userSB.String(), tmpl.Schema)
	if err != nil {
		base.Classification = domain.ClassUnknown
		base.AnswerText = nil
		base.Source = "llm_error"
		base.UpdatedAt = now
		return base
	}

	var parsed struct {
		CanAnswer         bool     `json:"can_answer"`
		Classification    string   `json:"classification"`
		AnswerText        string   `json:"answer_text"`
		SupportingFactIDs []string `json:"supporting_fact_ids"`
		Reason            string   `json:"reason"`
		Confidence        float64  `json:"confidence"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		base.Classification = domain.ClassUnknown
		base.AnswerText = nil
		return base
	}

	validFactIDs := grounding.FilterValidFactIDs(parsed.SupportingFactIDs)
	mv := g.llm.ModelVersion()
	pv := tmpl.Version
	base.ModelVersion = &mv
	base.PromptVersion = &pv
	base.Confidence = parsed.Confidence
	base.UpdatedAt = now

	if !parsed.CanAnswer || strings.TrimSpace(parsed.AnswerText) == "" || len(validFactIDs) == 0 {
		base.Classification = domain.ClassUnknown
		base.AnswerText = nil
		base.SupportingFactIDs = []uuid.UUID{}
		base.Source = "llm_refusal"
		base.HumanApproved = false
		return base
	}

	// LLM-generated answers are NEVER auto-approved; maximum classification is DRAFT.
	txt := strings.TrimSpace(parsed.AnswerText)
	base.AnswerText = &txt
	base.Classification = domain.ClassDraft
	base.SupportingFactIDs = validFactIDs
	base.Source = "llm"
	base.HumanApproved = false
	return base
}

func fallbackTailoring(job domain.Job, grounding candidate.GroundingBundle, promptVer string) TailoringOutput {
	var skills []string
	var projects []string
	var factIDs []uuid.UUID
	jdLower := strings.ToLower(job.Description + " " + job.Title)

	if grounding.Profile != nil {
		for _, s := range grounding.Profile.Skills {
			if strings.Contains(jdLower, strings.ToLower(s)) || len(skills) < 5 {
				skills = append(skills, s)
			}
		}
	}
	for _, f := range grounding.ByCategory[domain.FactSkill] {
		if strings.Contains(jdLower, strings.ToLower(f.FactKey)) || strings.Contains(jdLower, strings.ToLower(f.FactValue)) {
			skills = append(skills, f.FactValue)
			factIDs = append(factIDs, f.ID)
		}
	}
	for _, f := range grounding.ByCategory[domain.FactProject] {
		projects = append(projects, f.FactKey+": "+f.FactValue)
		factIDs = append(factIDs, f.ID)
	}
	return TailoringOutput{
		EmphasizedSkills:    nonNilStrings(skills),
		HighlightedProjects: nonNilStrings(projects),
		SupportingFactIDs:   nonNilUUIDs(factIDs),
		Uncertainties:       []string{},
		ModelVersion:        "deterministic-fallback",
		PromptVersion:       promptVer,
	}
}

func fallbackCoverLetter(job domain.Job, grounding candidate.GroundingBundle, promptVer string) CoverLetterOutput {
	var factIDs []uuid.UUID
	name := "Candidate"
	edu := "undergraduate engineering student"
	if grounding.Profile != nil {
		name = grounding.Profile.FullName
		edu = fmt.Sprintf("%s student in %s at %s (expected graduation %d)",
			grounding.Profile.Degree, grounding.Profile.Major, grounding.Profile.University, grounding.Profile.ExpectedGraduationYear)
	}
	var highlights []string
	for _, f := range grounding.ByCategory[domain.FactProject] {
		highlights = append(highlights, f.FactKey)
		factIDs = append(factIDs, f.ID)
	}
	var skills []string
	if grounding.Profile != nil {
		skills = append(skills, grounding.Profile.Skills...)
	}
	for _, f := range grounding.ByCategory[domain.FactSkill] {
		skills = append(skills, f.FactValue)
		factIDs = append(factIDs, f.ID)
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Dear %s Hiring Team,\n\n", job.CompanyName))
	sb.WriteString(fmt.Sprintf("I am writing to apply for the %s position at %s. I am currently a %s.", job.Title, job.CompanyName, edu))
	if len(skills) > 0 {
		sb.WriteString(" My verified technical skills include " + strings.Join(skills, ", ") + ".")
	}
	if len(highlights) > 0 {
		sb.WriteString(" Through projects such as " + strings.Join(highlights, ", ") + ", I have built practical software and systems experience.")
	}
	sb.WriteString(fmt.Sprintf("\n\nSincerely,\n%s", name))

	return CoverLetterOutput{
		CoverLetter:       sb.String(),
		SupportingFactIDs: nonNilUUIDs(factIDs),
		Uncertainties:     []string{},
		Confidence:        0.75,
		ModelVersion:      "deterministic-fallback",
		PromptVersion:     promptVer,
	}
}

func fallbackDraftAnswer(job domain.Job, grounding candidate.GroundingBundle) string {
	var skills []string
	if grounding.Profile != nil {
		skills = append(skills, grounding.Profile.Skills...)
	}
	if len(skills) > 0 {
		return fmt.Sprintf("I am excited about the %s role at %s and bring hands-on experience with %s.",
			job.Title, job.CompanyName, strings.Join(skills, ", "))
	}
	return fmt.Sprintf("I am interested in contributing to the %s team at %s based on my engineering coursework and projects.", job.Title, job.CompanyName)
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilUUIDs(u []uuid.UUID) []uuid.UUID {
	if u == nil {
		return []uuid.UUID{}
	}
	return u
}
