package scoring

import (
	"testing"

	"github.com/devansh/internpilot/internal/domain"
)

func TestComputeScoreProficiencyWeightingAndBounds(t *testing.T) {
	cat := "Backend"
	job := domain.Job{
		Title:                  "Backend Engineering Intern",
		NormalizedRoleCategory: &cat,
		Description:            "Build distributed Go microservices and PostgreSQL schemas with Docker.",
		RequiredSkills:         []string{"Go", "PostgreSQL"},
		PreferredSkills:        []string{"Docker"},
	}
	company := &domain.Company{Name: "Acme", CompanyTier: domain.CompanyTierEstablishedTech}
	profile := domain.CandidateProfile{
		Major:              "CSE",
		Degree:             "B.Tech",
		Skills:             []string{"Go", "PostgreSQL", "Docker"},
		TechnicalInterests: []string{"Distributed Systems", "Microservices"},
	}
	prefs := domain.Preferences{
		PreferredRoles:        []string{"Backend Engineering"},
		PreferredCompanyTiers: []domain.CompanyTier{domain.CompanyTierEstablishedTech},
		MinRelevanceScore:     60,
	}

	profLearning := domain.ProficiencyCurrentlyLearning
	profStrong := domain.ProficiencyProfessionalExperience

	learningRes := ComputeScore(job, company, profile, prefs, []domain.CandidateFact{
		{Category: domain.FactSkill, FactKey: "Go", Proficiency: &profLearning, VerificationStatus: domain.FactVerified},
	}, domain.EligibilityPass, nil)

	// Override skills with learning-only facts vs professional experience facts.
	profileLearning := profile
	profileLearning.Skills = nil
	lowSkillRes := ComputeScore(job, company, profileLearning, prefs, []domain.CandidateFact{
		{Category: domain.FactSkill, FactKey: "Go", Proficiency: &profLearning, VerificationStatus: domain.FactVerified},
		{Category: domain.FactSkill, FactKey: "PostgreSQL", Proficiency: &profLearning, VerificationStatus: domain.FactVerified},
	}, domain.EligibilityPass, nil)

	highSkillRes := ComputeScore(job, company, profileLearning, prefs, []domain.CandidateFact{
		{Category: domain.FactSkill, FactKey: "Go", Proficiency: &profStrong, VerificationStatus: domain.FactVerified},
		{Category: domain.FactSkill, FactKey: "PostgreSQL", Proficiency: &profStrong, VerificationStatus: domain.FactVerified},
	}, domain.EligibilityPass, nil)

	if highSkillRes.Breakdown.TechnicalSkills <= lowSkillRes.Breakdown.TechnicalSkills {
		t.Fatalf("expected professional_experience (%d) > currently_learning (%d)",
			highSkillRes.Breakdown.TechnicalSkills, lowSkillRes.Breakdown.TechnicalSkills)
	}
	if learningRes.TotalScore < 0 || learningRes.TotalScore > 100 {
		t.Fatalf("score %d out of [0,100]", learningRes.TotalScore)
	}
	if highSkillRes.Priority != domain.PriorityHigh {
		t.Fatalf("expected PriorityHigh, got %s (score=%d)", highSkillRes.Priority, highSkillRes.TotalScore)
	}
}

func TestHardFailAlwaysYieldsExcludedPriority(t *testing.T) {
	job := domain.Job{
		Title:           "Backend Engineering Intern",
		Description:     "Go PostgreSQL Docker microservices",
		RequiredSkills:  []string{"Go", "PostgreSQL"},
		PreferredSkills: []string{"Docker"},
	}
	company := &domain.Company{CompanyTier: domain.CompanyTierEstablishedTech}
	profile := domain.CandidateProfile{
		Major:  "CSE",
		Skills: []string{"Go", "PostgreSQL", "Docker"},
	}
	prefs := domain.Preferences{
		PreferredRoles:        []string{"Backend"},
		PreferredCompanyTiers: []domain.CompanyTier{domain.CompanyTierEstablishedTech},
		MinRelevanceScore:     50,
	}

	res := ComputeScore(job, company, profile, prefs, nil, domain.EligibilityFail, nil)
	if res.TotalScore < 60 {
		t.Fatalf("expected high raw skill/role score, got %d", res.TotalScore)
	}
	if res.Priority != domain.PriorityExcluded {
		t.Fatalf("hard FAIL must ALWAYS produce PriorityExcluded regardless of score %d, got %s", res.TotalScore, res.Priority)
	}
}

func TestNoFalsePositiveSkillKeywordMatch(t *testing.T) {
	job := domain.Job{
		Title:       "Platform Intern",
		Description: "Work on Google Cloud and MongoDB pipelines with good documentation.",
	}
	profile := domain.CandidateProfile{
		Major:  "CSE",
		Skills: []string{"Go"},
	}
	res := ComputeScore(job, nil, profile, domain.Preferences{}, nil, domain.EligibilityPass, nil)
	if len(res.MatchedSkills) != 0 {
		t.Fatalf("expected Go not to match Google/MongoDB/good, got %v", res.MatchedSkills)
	}
}
