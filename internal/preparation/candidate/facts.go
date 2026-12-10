package candidate

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

var validCategories = map[domain.FactCategory]bool{
	domain.FactEducation:           true,
	domain.FactDegree:              true,
	domain.FactGraduationYear:      true,
	domain.FactSkill:               true,
	domain.FactTechnicalExperience: true,
	domain.FactProject:             true,
	domain.FactEmployment:          true,
	domain.FactCertification:       true,
	domain.FactAchievement:         true,
	domain.FactPersonalInfo:        true,
	domain.FactAnswerBank:          true,
}

var validStatuses = map[domain.FactVerificationStatus]bool{
	domain.FactVerified:   true,
	domain.FactUnverified: true,
	domain.FactDisputed:   true,
}

// FactRepository manages candidate facts with verified vs unverified separation.
type FactRepository struct {
	store domain.CandidateStore
	nowFn func() time.Time
}

// NewFactRepository constructs a FactRepository backed by domain.CandidateStore.
func NewFactRepository(store domain.CandidateStore) *FactRepository {
	return &FactRepository{
		store: store,
		nowFn: time.Now,
	}
}

func (r *FactRepository) Create(ctx context.Context, fact *domain.CandidateFact) error {
	if fact == nil {
		return fmt.Errorf("%w: fact is required", domain.ErrInvalidInput)
	}
	if !validCategories[fact.Category] {
		return fmt.Errorf("%w: invalid fact category %q", domain.ErrInvalidInput, fact.Category)
	}
	if fact.VerificationStatus == "" {
		fact.VerificationStatus = domain.FactUnverified
	}
	if !validStatuses[fact.VerificationStatus] {
		return fmt.Errorf("%w: invalid verification_status %q", domain.ErrInvalidInput, fact.VerificationStatus)
	}
	if strings.TrimSpace(fact.FactKey) == "" || strings.TrimSpace(fact.FactValue) == "" {
		return fmt.Errorf("%w: fact_key and fact_value are required", domain.ErrInvalidInput)
	}
	now := r.nowFn().UTC()
	if fact.ID == uuid.Nil {
		fact.ID = uuid.New()
	}
	if fact.Source == "" {
		fact.Source = "user"
	}
	if len(fact.Metadata) == 0 {
		fact.Metadata = json.RawMessage(`{}`)
	}
	if fact.RecordedAt.IsZero() {
		fact.RecordedAt = now
	}
	fact.CreatedAt = now
	fact.UpdatedAt = now
	return r.store.CreateFact(ctx, fact)
}

func (r *FactRepository) Update(ctx context.Context, fact *domain.CandidateFact) error {
	if fact == nil || fact.ID == uuid.Nil {
		return fmt.Errorf("%w: fact id is required", domain.ErrInvalidInput)
	}
	if fact.Category != "" && !validCategories[fact.Category] {
		return fmt.Errorf("%w: invalid fact category %q", domain.ErrInvalidInput, fact.Category)
	}
	if fact.VerificationStatus != "" && !validStatuses[fact.VerificationStatus] {
		return fmt.Errorf("%w: invalid verification_status %q", domain.ErrInvalidInput, fact.VerificationStatus)
	}
	fact.UpdatedAt = r.nowFn().UTC()
	return r.store.UpdateFact(ctx, fact)
}

func (r *FactRepository) Delete(ctx context.Context, candidateID, factID uuid.UUID) error {
	return r.store.DeleteFact(ctx, candidateID, factID)
}

func (r *FactRepository) List(ctx context.Context, candidateID uuid.UUID, category *domain.FactCategory, status *domain.FactVerificationStatus) ([]domain.CandidateFact, error) {
	return r.store.ListFacts(ctx, candidateID, category, status)
}

// ListVerified returns only verified facts eligible to ground generated answers and tailoring.
func (r *FactRepository) ListVerified(ctx context.Context, candidateID uuid.UUID) ([]domain.CandidateFact, error) {
	v := domain.FactVerified
	return r.store.ListFacts(ctx, candidateID, nil, &v)
}

// ListUnverified returns facts awaiting candidate verification (never used as verified grounding).
func (r *FactRepository) ListUnverified(ctx context.Context, candidateID uuid.UUID) ([]domain.CandidateFact, error) {
	u := domain.FactUnverified
	return r.store.ListFacts(ctx, candidateID, nil, &u)
}

// GroundingBundle indexes strictly verified candidate facts for safe provenance-tracked generation.
type GroundingBundle struct {
	Profile       *domain.CandidateProfile
	VerifiedFacts []domain.CandidateFact
	ByID          map[uuid.UUID]domain.CandidateFact
	ByCategory    map[domain.FactCategory][]domain.CandidateFact
}

// BuildGroundingBundle filters facts strictly to FactVerified and indexes them by ID and category.
func BuildGroundingBundle(profile *domain.CandidateProfile, facts []domain.CandidateFact) GroundingBundle {
	b := GroundingBundle{
		Profile:    profile,
		ByID:       make(map[uuid.UUID]domain.CandidateFact),
		ByCategory: make(map[domain.FactCategory][]domain.CandidateFact),
	}
	for _, f := range facts {
		if f.VerificationStatus != domain.FactVerified {
			continue
		}
		b.VerifiedFacts = append(b.VerifiedFacts, f)
		b.ByID[f.ID] = f
		b.ByCategory[f.Category] = append(b.ByCategory[f.Category], f)
	}
	return b
}

// HasVerifiedCategory reports whether at least one verified fact exists in category.
func (b GroundingBundle) HasVerifiedCategory(cat domain.FactCategory) bool {
	return len(b.ByCategory[cat]) > 0
}

// LookupPersonalValue resolves standard profile fields from CandidateProfile or verified personal_info/education facts.
func (b GroundingBundle) LookupPersonalValue(key string) (string, []uuid.UUID, bool) {
	normKey := strings.ToLower(strings.TrimSpace(key))
	if b.Profile != nil {
		switch normKey {
		case "full_name", "name":
			if strings.TrimSpace(b.Profile.FullName) != "" {
				return b.Profile.FullName, nil, true
			}
		case "email":
			if strings.TrimSpace(b.Profile.Email) != "" {
				return b.Profile.Email, nil, true
			}
		case "phone", "phone_number":
			if b.Profile.Phone != nil && strings.TrimSpace(*b.Profile.Phone) != "" {
				return *b.Profile.Phone, nil, true
			}
		case "location", "city":
			if strings.TrimSpace(b.Profile.Location) != "" {
				return b.Profile.Location, nil, true
			}
		case "university", "school", "college":
			if strings.TrimSpace(b.Profile.University) != "" {
				return b.Profile.University, nil, true
			}
		case "degree":
			if strings.TrimSpace(b.Profile.Degree) != "" {
				return b.Profile.Degree, nil, true
			}
		case "major", "branch", "field_of_study":
			if strings.TrimSpace(b.Profile.Major) != "" {
				return b.Profile.Major, nil, true
			}
		case "graduation_year", "expected_graduation_year":
			if b.Profile.ExpectedGraduationYear > 0 {
				return fmt.Sprintf("%d", b.Profile.ExpectedGraduationYear), nil, true
			}
		case "current_academic_year", "academic_year":
			if b.Profile.CurrentAcademicYear > 0 {
				return fmt.Sprintf("%d", b.Profile.CurrentAcademicYear), nil, true
			}
		case "linkedin_url", "linkedin":
			if b.Profile.LinkedInURL != nil && strings.TrimSpace(*b.Profile.LinkedInURL) != "" {
				return *b.Profile.LinkedInURL, nil, true
			}
		case "github_url", "github":
			if b.Profile.GitHubURL != nil && strings.TrimSpace(*b.Profile.GitHubURL) != "" {
				return *b.Profile.GitHubURL, nil, true
			}
		case "portfolio_url", "website", "portfolio":
			if b.Profile.PortfolioURL != nil && strings.TrimSpace(*b.Profile.PortfolioURL) != "" {
				return *b.Profile.PortfolioURL, nil, true
			}
		}
	}

	for _, f := range b.VerifiedFacts {
		if strings.EqualFold(strings.TrimSpace(f.FactKey), normKey) {
			return f.FactValue, []uuid.UUID{f.ID}, true
		}
	}
	return "", nil, false
}

// FormatVerifiedFactsForPrompt formats verified facts with IDs for LLM provenance citation.
func (b GroundingBundle) FormatVerifiedFactsForPrompt() string {
	var sb strings.Builder
	if b.Profile != nil {
		sb.WriteString(fmt.Sprintf("Candidate: %s, %s in %s at %s (Year %d, Expected Grad %d, Location %s)\n",
			b.Profile.FullName, b.Profile.Degree, b.Profile.Major, b.Profile.University,
			b.Profile.CurrentAcademicYear, b.Profile.ExpectedGraduationYear, b.Profile.Location))
		if len(b.Profile.Skills) > 0 {
			sb.WriteString("Verified Profile Skills: " + strings.Join(b.Profile.Skills, ", ") + "\n")
		}
	}
	sb.WriteString("Verified Candidate Facts:\n")
	for _, f := range b.VerifiedFacts {
		prof := ""
		if f.Proficiency != nil {
			prof = fmt.Sprintf(" [proficiency=%s]", *f.Proficiency)
		}
		sb.WriteString(fmt.Sprintf("- id=%s category=%s key=%q value=%q%s\n",
			f.ID.String(), f.Category, f.FactKey, f.FactValue, prof))
	}
	return sb.String()
}

// FilterValidFactIDs retains only UUIDs that actually belong to verified facts in the bundle.
func (b GroundingBundle) FilterValidFactIDs(rawIDs []string) []uuid.UUID {
	seen := make(map[uuid.UUID]bool)
	var out []uuid.UUID
	for _, raw := range rawIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			continue
		}
		if _, ok := b.ByID[id]; ok && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if out == nil {
		return []uuid.UUID{}
	}
	return out
}
