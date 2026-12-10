package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func repoRootPath(t *testing.T, rel string) string {
	t.Helper()
	return filepath.Join("..", rel)
}

func TestATSGreenhouseFixture(t *testing.T) {
	data, err := os.ReadFile(repoRootPath(t, "testdata/ats/greenhouse_jobs.json"))
	if err != nil {
		t.Fatalf("read greenhouse fixture: %v", err)
	}

	var payload struct {
		Jobs []struct {
			ID          int64  `json:"id"`
			Title       string `json:"title"`
			UpdatedAt   string `json:"updated_at"`
			AbsoluteURL string `json:"absolute_url"`
			Content     string `json:"content"`
			Location    struct {
				Name string `json:"name"`
			} `json:"location"`
		} `json:"jobs"`
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal greenhouse fixture: %v", err)
	}
	if len(payload.Jobs) != 4 || payload.Meta.Total != 4 {
		t.Fatalf("expected 4 greenhouse jobs and meta.total=4, got len=%d total=%d", len(payload.Jobs), payload.Meta.Total)
	}
	for _, job := range payload.Jobs {
		if job.ID == 0 || strings.TrimSpace(job.Title) == "" || !strings.HasPrefix(job.AbsoluteURL, "https://boards.greenhouse.io/") {
			t.Fatalf("invalid greenhouse job entry: %+v", job)
		}
		if strings.TrimSpace(job.Content) == "" || strings.TrimSpace(job.Location.Name) == "" {
			t.Fatalf("missing content or location on greenhouse job %d", job.ID)
		}
	}
}

func TestATSLeverFixture(t *testing.T) {
	data, err := os.ReadFile(repoRootPath(t, "testdata/ats/lever_postings.json"))
	if err != nil {
		t.Fatalf("read lever fixture: %v", err)
	}

	var postings []struct {
		ID               string `json:"id"`
		Text             string `json:"text"`
		WorkplaceType    string `json:"workplaceType"`
		HostedURL        string `json:"hostedUrl"`
		ApplyURL         string `json:"applyUrl"`
		DescriptionPlain string `json:"descriptionPlain"`
		Categories       struct {
			Commitment string `json:"commitment"`
			Location   string `json:"location"`
		} `json:"categories"`
	}
	if err := json.Unmarshal(data, &postings); err != nil {
		t.Fatalf("unmarshal lever fixture: %v", err)
	}
	if len(postings) != 3 {
		t.Fatalf("expected 3 lever postings, got %d", len(postings))
	}
	for _, p := range postings {
		if p.ID == "" || p.Text == "" || !strings.HasPrefix(p.ApplyURL, "https://jobs.lever.co/") {
			t.Fatalf("invalid lever posting: %+v", p)
		}
		switch p.WorkplaceType {
		case "onsite", "hybrid", "remote", "unspecified":
		default:
			t.Fatalf("invalid lever workplaceType %q on posting %s", p.WorkplaceType, p.ID)
		}
		if p.Categories.Commitment == "" || p.DescriptionPlain == "" {
			t.Fatalf("missing commitment or descriptionPlain on lever posting %s", p.ID)
		}
	}
}

func TestATSAshbyFixture(t *testing.T) {
	data, err := os.ReadFile(repoRootPath(t, "testdata/ats/ashby_board.json"))
	if err != nil {
		t.Fatalf("read ashby fixture: %v", err)
	}

	var payload struct {
		APIVersion string `json:"apiVersion"`
		Jobs       []struct {
			ID               string `json:"id"`
			Title            string `json:"title"`
			IsListed         bool   `json:"isListed"`
			JobURL           string `json:"jobUrl"`
			ApplyURL         string `json:"applyUrl"`
			DescriptionPlain string `json:"descriptionPlain"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("unmarshal ashby fixture: %v", err)
	}
	if payload.APIVersion != "1" || len(payload.Jobs) != 3 {
		t.Fatalf("unexpected ashby payload version=%q len=%d", payload.APIVersion, len(payload.Jobs))
	}

	var listedCount, unlistedCount int
	for _, j := range payload.Jobs {
		if j.ID == "" || j.Title == "" || !strings.HasPrefix(j.ApplyURL, "https://jobs.ashbyhq.com/") {
			t.Fatalf("invalid ashby job: %+v", j)
		}
		if j.IsListed {
			listedCount++
		} else {
			unlistedCount++
		}
	}
	if listedCount != 2 || unlistedCount != 1 {
		t.Fatalf("expected 2 listed and 1 unlisted ashby job, got %d / %d", listedCount, unlistedCount)
	}
}

func TestATSGenericCareersJSONLDFixture(t *testing.T) {
	data, err := os.ReadFile(repoRootPath(t, "testdata/ats/generic_careers_jsonld.html"))
	if err != nil {
		t.Fatalf("read generic careers HTML fixture: %v", err)
	}

	re := regexp.MustCompile(`(?s)<script type="application/ld\+json">\s*(.*?)\s*</script>`)
	matches := re.FindSubmatch(data)
	if len(matches) < 2 {
		t.Fatal("missing application/ld+json script block in generic_careers_jsonld.html")
	}

	var postings []struct {
		Type           string `json:"@type"`
		Title          string `json:"title"`
		EmploymentType string `json:"employmentType"`
		ValidThrough   string `json:"validThrough"`
		URL            string `json:"url"`
	}
	if err := json.Unmarshal(matches[1], &postings); err != nil {
		t.Fatalf("unmarshal embedded JSON-LD: %v", err)
	}
	if len(postings) != 2 {
		t.Fatalf("expected 2 JSON-LD JobPosting objects, got %d", len(postings))
	}
	for _, p := range postings {
		if p.Type != "JobPosting" || p.Title == "" || p.URL == "" {
			t.Fatalf("invalid JSON-LD posting: %+v", p)
		}
	}
}

func TestATSMalformedAndClosedFixture(t *testing.T) {
	data, err := os.ReadFile(repoRootPath(t, "testdata/ats/malformed_and_closed.json"))
	if err != nil {
		t.Fatalf("read malformed_and_closed fixture: %v", err)
	}

	var bundle struct {
		SchemaVersion string `json:"schema_version"`
		Cases         []struct {
			ID               string          `json:"id"`
			ATSType          string          `json:"ats_type"`
			ExpectedBehavior string          `json:"expected_behavior"`
			RawBody          json.RawMessage `json:"raw_body"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &bundle); err != nil {
		t.Fatalf("unmarshal malformed_and_closed bundle: %v", err)
	}
	if len(bundle.Cases) < 6 {
		t.Fatalf("expected at least 6 edge cases, got %d", len(bundle.Cases))
	}

	requiredIDs := map[string]bool{
		"malformed_truncated_json":      false,
		"malformed_wrong_root_type":     false,
		"closed_and_removed_greenhouse": false,
		"closed_ashby_unlisted":         false,
		"unsafe_ssrf_application_url":   false,
		"xss_and_missing_title":         false,
	}
	for _, c := range bundle.Cases {
		if _, ok := requiredIDs[c.ID]; ok {
			requiredIDs[c.ID] = true
		}
		if len(c.RawBody) == 0 || c.ATSType == "" || c.ExpectedBehavior == "" {
			t.Fatalf("incomplete edge case: %+v", c)
		}
	}
	for id, seen := range requiredIDs {
		if !seen {
			t.Fatalf("missing required edge case %q", id)
		}
	}
}
