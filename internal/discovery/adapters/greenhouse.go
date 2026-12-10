package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/discovery/normalization"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

const defaultGreenhouseBaseURL = "https://boards-api.greenhouse.io"

// GreenhouseAdapter fetches and normalizes postings from the Greenhouse Job Board API.
type GreenhouseAdapter struct {
	baseURL    string
	httpClient *http.Client
	nowFn      func() time.Time
}

// NewGreenhouseAdapter constructs a GreenhouseAdapter. Pass empty baseURL for production default.
func NewGreenhouseAdapter(baseURL string, client *http.Client) *GreenhouseAdapter {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = defaultGreenhouseBaseURL
	}
	if client == nil {
		client = NewHTTPClient(20 * time.Second)
	}
	return &GreenhouseAdapter{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: client,
		nowFn:      time.Now,
	}
}

func (a *GreenhouseAdapter) Type() domain.ATSType { return domain.ATSGreenhouse }

type greenhouseResponse struct {
	Jobs []greenhouseJob `json:"jobs"`
	Meta struct {
		Total int `json:"total"`
	} `json:"meta"`
}

type greenhouseJob struct {
	ID                  int64   `json:"id"`
	InternalJobID       int64   `json:"internal_job_id"`
	Title               string  `json:"title"`
	CompanyName         string  `json:"company_name"`
	AbsoluteURL         string  `json:"absolute_url"`
	RequisitionID       *string `json:"requisition_id"`
	UpdatedAt           string  `json:"updated_at"`
	FirstPublished      string  `json:"first_published"`
	ApplicationDeadline *string `json:"application_deadline"`
	Content             string  `json:"content"`
	Location            struct {
		Name string `json:"name"`
	} `json:"location"`
	Offices []struct {
		Name     string `json:"name"`
		Location string `json:"location"`
	} `json:"offices"`
	Departments []struct {
		Name string `json:"name"`
	} `json:"departments"`
	Metadata json.RawMessage `json:"metadata"`
}

func (a *GreenhouseAdapter) FetchJobs(ctx context.Context, company domain.Company) ([]domain.DiscoveredJob, error) {
	board := resolveBoardIdentifier(company)
	if board == "" {
		return nil, fmt.Errorf("%w: missing greenhouse board identifier for %s", domain.ErrInvalidInput, company.Name)
	}

	endpoint := fmt.Sprintf("%s/v1/boards/%s/jobs?content=true", a.baseURL, url.PathEscape(board))
	body, status, etag, err := fetchBytes(ctx, a.httpClient, endpoint, "application/json")
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%w: greenhouse returned HTTP %d", domain.ErrExternalSource, status)
	}

	var parsed greenhouseResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("%w: decode greenhouse response: %v", domain.ErrExternalSource, err)
	}

	now := a.nowFn().UTC()
	out := make([]domain.DiscoveredJob, 0, len(parsed.Jobs))
	for _, gj := range parsed.Jobs {
		rawJob, _ := json.Marshal(gj)
		extID := strconv.FormatInt(gj.ID, 10)

		// Per ATS_RESEARCH_NOTES.md: content is HTML-entity-encoded; unescape before HTML stripping.
		unescaped := html.UnescapeString(gj.Content)
		desc := normalization.StripHTML(unescaped)

		var deptNames []string
		for _, d := range gj.Departments {
			if d.Name != "" {
				deptNames = append(deptNames, d.Name)
			}
		}
		var extraLocs []string
		for _, off := range gj.Offices {
			if off.Location != "" {
				extraLocs = append(extraLocs, off.Location)
			} else if off.Name != "" {
				extraLocs = append(extraLocs, off.Name)
			}
		}

		locRaw := strings.TrimSpace(gj.Location.Name)
		normLocs := normalization.NormalizeLocations(locRaw, extraLocs...)
		workMode := normalization.NormalizeWorkMode(locRaw + " " + strings.Join(normLocs, " "))
		jobType := normalization.NormalizeJobType(gj.Title, strings.Join(deptNames, " "))
		roleCat := normalization.ClassifyRoleCategory(gj.Title)
		appURL := strings.TrimSpace(gj.AbsoluteURL)

		var postedAt *time.Time
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(gj.FirstPublished)); err == nil {
			u := t.UTC()
			postedAt = &u
		} else if t, err := time.Parse(time.RFC3339, strings.TrimSpace(gj.UpdatedAt)); err == nil {
			u := t.UTC()
			postedAt = &u
		}
		var deadline *time.Time
		if gj.ApplicationDeadline != nil {
			if t, err := time.Parse(time.RFC3339, strings.TrimSpace(*gj.ApplicationDeadline)); err == nil {
				u := t.UTC()
				deadline = &u
			}
		}

		metaJSON, _ := json.Marshal(map[string]any{
			"departments":    deptNames,
			"requisition_id": gj.RequisitionID,
			"metadata":       gj.Metadata,
		})

		src := domain.JobSource{
			ID:            uuid.New(),
			CompanyID:     company.ID,
			SourceType:    "greenhouse",
			ExternalJobID: extID,
			SourceURL:     appURL,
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
			DedupeKey:               normalization.DedupeKey(company.ID, gj.Title, appURL),
			Title:                   normalization.CollapseWhitespace(gj.Title),
			NormalizedRoleCategory:  &roleCat,
			Description:             desc,
			OfficialJobURL:          appURL,
			ApplicationURL:          appURL,
			LocationRaw:             strPtrIfNonEmpty(locRaw),
			NormalizedLocations:     normLocs,
			WorkMode:                workMode,
			JobType:                 jobType,
			StipendAmount:           nil, // Unknown compensation remains nil
			StipendCurrency:         nil,
			StipendPeriod:           nil,
			EligibleAcademicYears:   []int{},
			EligibleGraduationYears: []int{},
			RequiredSkills:          []string{},
			PreferredSkills:         []string{},
			PostingDate:             postedAt,
			Deadline:                deadline,
			PublicationStatus:       domain.PubStatusActive,
			VerificationStatus:      domain.VerificationVerified,
			LastVerifiedAt:          now,
			ContentHash:             normalization.ContentHash(gj.Title, desc, appURL, locRaw, workMode, jobType),
			RawMetadata:             metaJSON,
			CreatedAt:               now,
			UpdatedAt:               now,
		}
		out = append(out, domain.DiscoveredJob{Source: src, Job: job})
	}
	return out, nil
}
