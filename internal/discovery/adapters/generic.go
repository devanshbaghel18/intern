package adapters

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/discovery/normalization"
	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

var (
	jsonLDRe = regexp.MustCompile(`(?is)<script[^>]*type=["']application/ld\+json["'][^>]*>(.*?)</script>`)
	anchorRe = regexp.MustCompile(`(?is)<a[^>]*href=["']([^"']+)["'][^>]*>(.*?)</a>`)
)

var antiBotOrAuthMarkers = []string{
	"cf-chl-",
	"challenge-platform",
	"verify you are human",
	"g-recaptcha",
	"hcaptcha",
	"challenges.cloudflare.com/turnstile",
	"sign in to view",
	"please log in",
	"authentication required",
}

// GenericCareersAdapter parses public careers pages via JSON-LD JobPosting blocks
// or engineering job links, without ever bypassing login or anti-bot walls.
type GenericCareersAdapter struct {
	httpClient *http.Client
	nowFn      func() time.Time
}

// NewGenericCareersAdapter constructs a GenericCareersAdapter.
func NewGenericCareersAdapter(client *http.Client) *GenericCareersAdapter {
	if client == nil {
		client = NewHTTPClient(20 * time.Second)
	}
	return &GenericCareersAdapter{
		httpClient: client,
		nowFn:      time.Now,
	}
}

func (a *GenericCareersAdapter) Type() domain.ATSType { return domain.ATSGeneric }

func (a *GenericCareersAdapter) FetchJobs(ctx context.Context, company domain.Company) ([]domain.DiscoveredJob, error) {
	target := ""
	if company.CareersURL != nil && strings.TrimSpace(*company.CareersURL) != "" {
		target = strings.TrimSpace(*company.CareersURL)
	} else if company.WebsiteURL != nil && strings.TrimSpace(*company.WebsiteURL) != "" {
		target = strings.TrimSpace(*company.WebsiteURL)
	}
	if target == "" {
		return nil, fmt.Errorf("%w: missing careers_url for %s", domain.ErrInvalidInput, company.Name)
	}

	body, status, etag, err := fetchBytes(ctx, a.httpClient, target, "text/html,application/xhtml+xml,application/json")
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests {
		return nil, fmt.Errorf("%w: careers page returned HTTP %d", ErrUnsupportedSource, status)
	}
	if status < 200 || status >= 300 {
		return nil, fmt.Errorf("%w: careers page returned HTTP %d", domain.ErrExternalSource, status)
	}

	rawHTML := string(body)
	lowerHTML := strings.ToLower(rawHTML)
	for _, marker := range antiBotOrAuthMarkers {
		if strings.Contains(lowerHTML, marker) {
			return nil, fmt.Errorf("%w: anti-bot or login wall detected (%s)", ErrUnsupportedSource, marker)
		}
	}

	baseURL, _ := url.Parse(target)
	now := a.nowFn().UTC()

	// 1) Prefer structured JSON-LD JobPosting blocks
	postings := extractJSONLDJobPostings(rawHTML)
	if len(postings) > 0 {
		out := make([]domain.DiscoveredJob, 0, len(postings))
		for _, p := range postings {
			rawJob, _ := json.Marshal(p)
			title := normalization.CollapseWhitespace(p.Title)
			if title == "" {
				continue
			}
			jobURL := resolveRelativeURL(baseURL, p.URL)
			if jobURL == "" {
				jobURL = target
			}
			desc := normalization.StripHTML(p.Description)
			locRaw := extractJSONLDLocation(p.JobLocation)
			normLocs := normalization.NormalizeLocations(locRaw)
			workMode := normalization.NormalizeWorkMode(p.JobLocationType + " " + locRaw)
			jobType := normalization.NormalizeJobType(title, p.EmploymentType)
			roleCat := normalization.ClassifyRoleCategory(title)
			extID := externalIDFromLink(jobURL, title)

			var postedAt *time.Time
			if t, err := parseFlexibleDate(p.DatePosted); err == nil {
				postedAt = &t
			}
			var validThrough *time.Time
			if t, err := parseFlexibleDate(p.ValidThrough); err == nil {
				validThrough = &t
			}

			src := domain.JobSource{
				ID:            uuid.New(),
				CompanyID:     company.ID,
				SourceType:    "careers_page",
				ExternalJobID: extID,
				SourceURL:     jobURL,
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
				DedupeKey:               normalization.DedupeKey(company.ID, title, jobURL),
				Title:                   title,
				NormalizedRoleCategory:  &roleCat,
				Description:             desc,
				OfficialJobURL:          jobURL,
				ApplicationURL:          jobURL,
				LocationRaw:             strPtrIfNonEmpty(locRaw),
				NormalizedLocations:     normLocs,
				WorkMode:                workMode,
				JobType:                 jobType,
				EligibleAcademicYears:   []int{},
				EligibleGraduationYears: []int{},
				RequiredSkills:          []string{},
				PreferredSkills:         []string{},
				PostingDate:             postedAt,
				Deadline:                validThrough,
				PublicationStatus:       domain.PubStatusActive,
				VerificationStatus:      domain.VerificationVerified,
				LastVerifiedAt:          now,
				ContentHash:             normalization.ContentHash(title, desc, jobURL, locRaw, workMode, jobType),
				RawMetadata:             rawJob,
				CreatedAt:               now,
				UpdatedAt:               now,
			}
			out = append(out, domain.DiscoveredJob{Source: src, Job: job})
		}
		if len(out) > 0 {
			return out, nil
		}
	}

	// 2) Fallback: extract engineering role links from HTML anchors
	matches := anchorRe.FindAllStringSubmatch(rawHTML, -1)
	seen := make(map[string]bool)
	var out []domain.DiscoveredJob
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		href := strings.TrimSpace(html.UnescapeString(m[1]))
		linkText := normalization.StripHTML(m[2])
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(strings.ToLower(href), "javascript:") {
			continue
		}
		if !normalization.IsEngineeringRole(linkText) {
			continue
		}
		resolved := resolveRelativeURL(baseURL, href)
		if resolved == "" || seen[resolved] {
			continue
		}
		seen[resolved] = true
		roleCat := normalization.ClassifyRoleCategory(linkText)
		jobType := normalization.NormalizeJobType(linkText, "")
		extID := externalIDFromLink(resolved, linkText)
		rawMeta, _ := json.Marshal(map[string]string{"url": resolved, "title": linkText})

		src := domain.JobSource{
			ID:            uuid.New(),
			CompanyID:     company.ID,
			SourceType:    "careers_page",
			ExternalJobID: extID,
			SourceURL:     resolved,
			RawPayload:    rawMeta,
			PayloadHash:   payloadHash(rawMeta),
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
			DedupeKey:               normalization.DedupeKey(company.ID, linkText, resolved),
			Title:                   linkText,
			NormalizedRoleCategory:  &roleCat,
			Description:             "",
			OfficialJobURL:          resolved,
			ApplicationURL:          resolved,
			NormalizedLocations:     []string{},
			WorkMode:                domain.WorkModeUnknown,
			JobType:                 jobType,
			EligibleAcademicYears:   []int{},
			EligibleGraduationYears: []int{},
			RequiredSkills:          []string{},
			PreferredSkills:         []string{},
			PublicationStatus:       domain.PubStatusActive,
			VerificationStatus:      domain.VerificationUnverified,
			LastVerifiedAt:          now,
			ContentHash:             normalization.ContentHash(linkText, "", resolved, "", domain.WorkModeUnknown, jobType),
			RawMetadata:             rawMeta,
			CreatedAt:               now,
			UpdatedAt:               now,
		}
		out = append(out, domain.DiscoveredJob{Source: src, Job: job})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no machine-readable job postings found on careers page", ErrUnsupportedSource)
	}
	return out, nil
}

type jsonLDJobPosting struct {
	Type            string          `json:"@type"`
	Title           string          `json:"title"`
	Description     string          `json:"description"`
	URL             string          `json:"url"`
	DatePosted      string          `json:"datePosted"`
	ValidThrough    string          `json:"validThrough"`
	EmploymentType  string          `json:"employmentType"`
	JobLocationType string          `json:"jobLocationType"`
	JobLocation     json.RawMessage `json:"jobLocation"`
}

func extractJSONLDJobPostings(rawHTML string) []jsonLDJobPosting {
	blocks := jsonLDRe.FindAllStringSubmatch(rawHTML, -1)
	var out []jsonLDJobPosting
	for _, b := range blocks {
		if len(b) < 2 {
			continue
		}
		raw := strings.TrimSpace(b[1])
		if raw == "" {
			continue
		}
		var doc any
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			continue
		}
		collectJobPostings(doc, &out)
	}
	return out
}

func collectJobPostings(node any, out *[]jsonLDJobPosting) {
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			collectJobPostings(item, out)
		}
	case map[string]any:
		if graph, ok := v["@graph"]; ok {
			collectJobPostings(graph, out)
		}
		if t, ok := v["@type"].(string); ok && strings.EqualFold(t, "JobPosting") {
			b, err := json.Marshal(v)
			if err == nil {
				var jp jsonLDJobPosting
				if json.Unmarshal(b, &jp) == nil {
					*out = append(*out, jp)
				}
			}
		}
	}
}

func extractJSONLDLocation(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var obj struct {
		Address struct {
			AddressLocality string `json:"addressLocality"`
			AddressRegion   string `json:"addressRegion"`
			AddressCountry  string `json:"addressCountry"`
		} `json:"address"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		var parts []string
		for _, p := range []string{obj.Address.AddressLocality, obj.Address.AddressRegion, obj.Address.AddressCountry} {
			if s := strings.TrimSpace(p); s != "" {
				parts = append(parts, s)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, ", ")
		}
	}
	return ""
}

func resolveRelativeURL(base *url.URL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.String()
}

func externalIDFromLink(jobURL, title string) string {
	sum := sha256.Sum256([]byte(normalization.CanonicalizeURL(jobURL) + "|" + normalization.NormalizeTitle(title)))
	return hex.EncodeToString(sum[:16])
}

func parseFlexibleDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized date %q", raw)
}
