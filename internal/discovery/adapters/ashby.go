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

const defaultAshbyBaseURL = "https://api.ashbyhq.com"

// AshbyAdapter fetches and normalizes postings from Ashby's public Job Posting API.
type AshbyAdapter struct {
	baseURL    string
	httpClient *http.Client
	nowFn      func() time.Time
}

// NewAshbyAdapter constructs an AshbyAdapter. Pass empty baseURL for production default.
func NewAshbyAdapter(baseURL string, client *http.Client) *AshbyAdapter {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultAshbyBaseURL
	}
	if client == nil {
		client = NewHTTPClient(20 * time.Second)
	}
	return &AshbyAdapter{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: client,
		nowFn:      time.Now,
	}
}

func (a *AshbyAdapter) Type() domain.ATSType { return domain.ATSAshby }

type ashbyResponse struct {
	APIVersion string     `json:"apiVersion"`
	Jobs       []ashbyJob `json:"jobs"`
}

type ashbyCompensationComponent struct {
	CompensationType string   `json:"compensationType"`
	Interval         string   `json:"interval"`
	CurrencyCode     string   `json:"currencyCode"`
	MinValue         *float64 `json:"minValue"`
	MaxValue         *float64 `json:"maxValue"`
}

type ashbyCompensationTier struct {
	Components []ashbyCompensationComponent `json:"components"`
}

type ashbyCompensation struct {
	CompensationTierSummary             string                  `json:"compensationTierSummary"`
	ScrapeableCompensationSalarySummary string                  `json:"scrapeableCompensationSalarySummary"`
	CompensationTiers                   []ashbyCompensationTier `json:"compensationTiers"`
}

type ashbySecondaryLocation struct {
	Location string `json:"location"`
}

type ashbyJob struct {
	ID                                  string                   `json:"id"`
	Title                               string                   `json:"title"`
	Department                          string                   `json:"department"`
	Team                                string                   `json:"team"`
	EmploymentType                      string                   `json:"employmentType"`
	Location                            string                   `json:"location"`
	SecondaryLocations                  []ashbySecondaryLocation `json:"secondaryLocations"`
	IsListed                            *bool                    `json:"isListed"`
	IsRemote                            *bool                    `json:"isRemote"`
	WorkplaceType                       string                   `json:"workplaceType"`
	PublishedAt                         string                   `json:"publishedAt"`
	JobURL                              string                   `json:"jobUrl"`
	ApplyURL                            string                   `json:"applyUrl"`
	DescriptionHTML                     string                   `json:"descriptionHtml"`
	DescriptionPlain                    string                   `json:"descriptionPlain"`
	ShouldDisplayCompensationOnPostings bool                     `json:"shouldDisplayCompensationOnJobPostings"`
	Compensation                        *ashbyCompensation       `json:"compensation"`
}

func (a *AshbyAdapter) FetchJobs(ctx context.Context, company domain.Company) ([]domain.DiscoveredJob, error) {
	board := resolveBoardIdentifier(company)
	if board == "" {
		return nil, fmt.Errorf("%w: missing ashby board identifier for %s", domain.ErrInvalidInput, company.Name)
	}

	endpoint := fmt.Sprintf("%s/posting-api/job-board/%s?includeCompensation=true", a.baseURL, url.PathEscape(board))
	body, status, etag, err := fetchBytes(ctx, a.httpClient, endpoint, "application/json")
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%w: ashby returned HTTP %d", domain.ErrExternalSource, status)
	}

	var parsed ashbyResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("%w: decode ashby response: %v", domain.ErrExternalSource, err)
	}

	now := a.nowFn().UTC()
	out := make([]domain.DiscoveredJob, 0, len(parsed.Jobs))
	for _, aj := range parsed.Jobs {
		if aj.IsListed != nil && !*aj.IsListed {
			continue
		}
		rawJob, _ := json.Marshal(aj)

		desc := normalization.CollapseWhitespace(aj.DescriptionPlain)
		if desc == "" {
			desc = normalization.StripHTML(aj.DescriptionHTML)
		}

		var extras []string
		for _, sl := range aj.SecondaryLocations {
			if sl.Location != "" {
				extras = append(extras, sl.Location)
			}
		}
		normLocs := normalization.NormalizeLocations(aj.Location, extras...)

		workMode := normalization.NormalizeWorkMode(aj.WorkplaceType)
		if workMode == domain.WorkModeUnknown && aj.IsRemote != nil && *aj.IsRemote {
			workMode = domain.WorkModeRemote
		}
		jobType := normalization.NormalizeJobType(aj.Title, aj.EmploymentType)
		roleCat := normalization.ClassifyRoleCategory(aj.Title)

		appURL := strings.TrimSpace(aj.ApplyURL)
		officialURL := strings.TrimSpace(aj.JobURL)
		if appURL == "" {
			appURL = officialURL
		}
		if officialURL == "" {
			officialURL = appURL
		}

		var postedAt *time.Time
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(aj.PublishedAt)); err == nil {
			u := t.UTC()
			postedAt = &u
		}

		var stipendAmt *int64
		var stipendCur *string
		var stipendPer *domain.StipendPeriod
		if aj.ShouldDisplayCompensationOnPostings && aj.Compensation != nil {
			for _, tier := range aj.Compensation.CompensationTiers {
				for _, comp := range tier.Components {
					if !strings.EqualFold(comp.CompensationType, "Salary") && comp.CompensationType != "" {
						continue
					}
					if comp.MinValue != nil && *comp.MinValue > 0 && strings.TrimSpace(comp.CurrencyCode) != "" {
						per := normalizeInterval(comp.Interval)
						if per != "" {
							amt := int64(*comp.MinValue)
							cur := strings.ToUpper(strings.TrimSpace(comp.CurrencyCode))
							stipendAmt = &amt
							stipendCur = &cur
							stipendPer = &per
							break
						}
					}
				}
				if stipendAmt != nil {
					break
				}
			}
		}

		metaJSON, _ := json.Marshal(map[string]any{
			"department":      aj.Department,
			"team":            aj.Team,
			"employment_type": aj.EmploymentType,
			"compensation":    aj.Compensation,
		})

		src := domain.JobSource{
			ID:            uuid.New(),
			CompanyID:     company.ID,
			SourceType:    "ashby",
			ExternalJobID: aj.ID,
			SourceURL:     officialURL,
			RawPayload:    rawJob,
			PayloadHash:   payloadHash(rawJob),
			HTTPEtag:      strPtrIfNonEmpty(etag),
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
			DedupeKey:               normalization.DedupeKey(company.ID, aj.Title, appURL),
			Title:                   normalization.CollapseWhitespace(aj.Title),
			NormalizedRoleCategory:  &roleCat,
			Description:             desc,
			OfficialJobURL:          officialURL,
			ApplicationURL:          appURL,
			LocationRaw:             strPtrIfNonEmpty(aj.Location),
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
			ContentHash:             normalization.ContentHash(aj.Title, desc, appURL, aj.Location, workMode, jobType),
			RawMetadata:             metaJSON,
			CreatedAt:               now,
			UpdatedAt:               now,
		}
		out = append(out, domain.DiscoveredJob{Source: src, Job: job})
	}
	return out, nil
}
