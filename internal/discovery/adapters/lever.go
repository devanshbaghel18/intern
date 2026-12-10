package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/discovery/normalization"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

const (
	defaultLeverBaseURL = "https://api.lever.co"
	leverPageLimit      = 100
	leverMaxPages       = 20
)

// LeverAdapter fetches and normalizes postings from Lever's public Postings API with skip/limit pagination.
type LeverAdapter struct {
	baseURL    string
	httpClient *http.Client
	nowFn      func() time.Time
}

// NewLeverAdapter constructs a LeverAdapter. Pass empty baseURL for production default.
func NewLeverAdapter(baseURL string, client *http.Client) *LeverAdapter {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultLeverBaseURL
	}
	if client == nil {
		client = NewHTTPClient(20 * time.Second)
	}
	return &LeverAdapter{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: client,
		nowFn:      time.Now,
	}
}

func (a *LeverAdapter) Type() domain.ATSType { return domain.ATSLever }

type leverCategories struct {
	Commitment   string   `json:"commitment"`
	Location     string   `json:"location"`
	Team         string   `json:"team"`
	Department   string   `json:"department"`
	AllLocations []string `json:"allLocations"`
}

type leverSalaryRange struct {
	Min      *float64 `json:"min"`
	Max      *float64 `json:"max"`
	Currency string   `json:"currency"`
	Interval string   `json:"interval"`
}

type leverPosting struct {
	ID                   string `json:"id"`
	Text                 string `json:"text"`
	HostedURL            string `json:"hostedUrl"`
	ApplyURL             string `json:"applyUrl"`
	CreatedAt            int64  `json:"createdAt"`
	Country              string `json:"country"`
	WorkplaceType        string `json:"workplaceType"`
	Description          string `json:"description"`
	DescriptionPlain     string `json:"descriptionPlain"`
	DescriptionBody      string `json:"descriptionBody"`
	DescriptionBodyPlain string `json:"descriptionBodyPlain"`
	Opening              string `json:"opening"`
	OpeningPlain         string `json:"openingPlain"`
	Additional           string `json:"additional"`
	AdditionalPlain      string `json:"additionalPlain"`
	Lists                []struct {
		Text    string `json:"text"`
		Content string `json:"content"`
	} `json:"lists"`
	Categories        *leverCategories  `json:"categories"`
	SalaryRange       *leverSalaryRange `json:"salaryRange"`
	SalaryDescription string            `json:"salaryDescription"`
}

func (a *LeverAdapter) FetchJobs(ctx context.Context, company domain.Company) ([]domain.DiscoveredJob, error) {
	board := resolveBoardIdentifier(company)
	if board == "" {
		return nil, fmt.Errorf("%w: missing lever company identifier for %s", domain.ErrInvalidInput, company.Name)
	}

	var allPostings []leverPosting
	for page := 0; page < leverMaxPages; page++ {
		skip := page * leverPageLimit
		endpoint := fmt.Sprintf("%s/v0/postings/%s?mode=json&limit=%d&skip=%d", a.baseURL, url.PathEscape(board), leverPageLimit, skip)
		body, status, _, err := fetchBytes(ctx, a.httpClient, endpoint, "application/json")
		if err != nil {
			return nil, err
		}
		if status != http.StatusOK {
			return nil, fmt.Errorf("%w: lever returned HTTP %d", domain.ErrExternalSource, status)
		}

		var batch []leverPosting
		if err := json.Unmarshal(body, &batch); err != nil {
			return nil, fmt.Errorf("%w: decode lever response: %v", domain.ErrExternalSource, err)
		}
		allPostings = append(allPostings, batch...)
		if len(batch) < leverPageLimit {
			break
		}
	}

	now := a.nowFn().UTC()
	out := make([]domain.DiscoveredJob, 0, len(allPostings))
	for _, lp := range allPostings {
		rawJob, _ := json.Marshal(lp)

		var descParts []string
		for _, plain := range []string{lp.OpeningPlain, lp.DescriptionPlain, lp.DescriptionBodyPlain, lp.AdditionalPlain} {
			if s := normalization.CollapseWhitespace(plain); s != "" {
				descParts = append(descParts, s)
			}
		}
		if len(descParts) == 0 {
			for _, htmlPart := range []string{lp.Opening, lp.Description, lp.DescriptionBody, lp.Additional} {
				if s := normalization.StripHTML(htmlPart); s != "" {
					descParts = append(descParts, s)
				}
			}
		}
		for _, l := range lp.Lists {
			if l.Text != "" || l.Content != "" {
				descParts = append(descParts, normalization.CollapseWhitespace(l.Text+": "+normalization.StripHTML(l.Content)))
			}
		}
		desc := strings.Join(descParts, "\n")

		var locRaw, commitment, team, dept string
		var allLocs []string
		if lp.Categories != nil {
			locRaw = lp.Categories.Location
			commitment = lp.Categories.Commitment
			team = lp.Categories.Team
			dept = lp.Categories.Department
			allLocs = lp.Categories.AllLocations
		}
		normLocs := normalization.NormalizeLocations(locRaw, allLocs...)
		workMode := normalization.NormalizeWorkMode(lp.WorkplaceType)
		if workMode == domain.WorkModeUnknown {
			workMode = normalization.NormalizeWorkMode(locRaw)
		}
		jobType := normalization.NormalizeJobType(lp.Text, commitment)
		roleCat := normalization.ClassifyRoleCategory(lp.Text)

		appURL := strings.TrimSpace(lp.ApplyURL)
		officialURL := strings.TrimSpace(lp.HostedURL)
		if appURL == "" {
			appURL = officialURL
		}
		if officialURL == "" {
			officialURL = appURL
		}

		var postedAt *time.Time
		if lp.CreatedAt > 0 {
			t := time.UnixMilli(lp.CreatedAt).UTC()
			postedAt = &t
		}

		var stipendAmt *int64
		var stipendCur *string
		var stipendPer *domain.StipendPeriod
		if lp.SalaryRange != nil && lp.SalaryRange.Min != nil && *lp.SalaryRange.Min > 0 && strings.TrimSpace(lp.SalaryRange.Currency) != "" {
			amt := int64(*lp.SalaryRange.Min)
			cur := strings.ToUpper(strings.TrimSpace(lp.SalaryRange.Currency))
			per := normalizeInterval(lp.SalaryRange.Interval)
			if per != "" {
				stipendAmt = &amt
				stipendCur = &cur
				stipendPer = &per
			}
		}

		metaJSON, _ := json.Marshal(map[string]any{
			"team":               team,
			"department":         dept,
			"commitment":         commitment,
			"country":            lp.Country,
			"salary_description": lp.SalaryDescription,
		})

		src := domain.JobSource{
			ID:            uuid.New(),
			CompanyID:     company.ID,
			SourceType:    "lever",
			ExternalJobID: lp.ID,
			SourceURL:     officialURL,
			RawPayload:    rawJob,
			PayloadHash:   payloadHash(rawJob),
			LastSeenAt:    now,
			LastCheckedAt: now,
			SourceStatus:  "active",
			CreatedAt:     now,
			UpdatedAt:     now,
		}

		job := domain.Job{
			ID:                      uuid.New(),
			CompanyID:               company.ID,
			CompanyName:             company.Name,
			DedupeKey:               normalization.DedupeKey(company.ID, lp.Text, appURL),
			Title:                   normalization.CollapseWhitespace(lp.Text),
			NormalizedRoleCategory:  &roleCat,
			Description:             desc,
			OfficialJobURL:          officialURL,
			ApplicationURL:          appURL,
			LocationRaw:             strPtrIfNonEmpty(locRaw),
			NormalizedLocations:     normLocs,
			WorkMode:                workMode,
			JobType:                 jobType,
			StipendAmount:           stipendAmt,
			StipendCurrency:         stipendCur,
			StipendPeriod:           stipendPer,
			EligibleAcademicYears:   []int{},
			EligibleGraduationYears: []int{},
			RequiredSkills:          []string{},
			PreferredSkills:         []string{},
			PostingDate:             postedAt,
			PublicationStatus:       domain.PubStatusActive,
			VerificationStatus:      domain.VerificationVerified,
			LastVerifiedAt:          now,
			ContentHash:             normalization.ContentHash(lp.Text, desc, appURL, locRaw, workMode, jobType),
			RawMetadata:             metaJSON,
			CreatedAt:               now,
			UpdatedAt:               now,
		}
		out = append(out, domain.DiscoveredJob{Source: src, Job: job})
	}
	return out, nil
}

func normalizeInterval(raw string) domain.StipendPeriod {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(lower, "month"):
		return domain.StipendMonthly
	case strings.Contains(lower, "year") || strings.Contains(lower, "annual"):
		return domain.StipendAnnually
	case strings.Contains(lower, "hour"):
		return domain.StipendHourly
	default:
		return ""
	}
}
