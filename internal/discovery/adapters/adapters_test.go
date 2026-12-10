package adapters

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

func TestGreenhouseAdapterFixture(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/boards/acme/jobs" || r.URL.Query().Get("content") != "true" {
			t.Fatalf("unexpected request: %s", r.URL.String())
		}
		w.Header().Set("ETag", `"gh-v1"`)
		_, _ = w.Write([]byte(`{
			"jobs": [
				{
					"id": 1001,
					"internal_job_id": 501,
					"title": "Backend Engineering Intern",
					"company_name": "Acme",
					"absolute_url": "https://boards.greenhouse.io/acme/jobs/1001",
					"updated_at": "2026-12-10T10:00:00Z",
					"first_published": "2026-12-01T10:00:00Z",
					"application_deadline": null,
					"content": "&lt;p&gt;Work on distributed &amp;amp; cloud systems.&lt;/p&gt;",
					"location": {"name": "Remote - India"},
					"offices": [{"name": "Bengaluru", "location": "Bengaluru, India"}],
					"departments": [{"name": "Infrastructure"}],
					"metadata": [
						{"id": 1, "name": "Track", "value": "Systems", "value_type": "single_select"},
						{"id": 2, "name": "Tags", "value": ["Go", "K8s"], "value_type": "multi_select"}
					]
				},
				{
					"id": 1002,
					"title": "Platform Intern",
					"absolute_url": "https://boards.greenhouse.io/acme/jobs/1002",
					"updated_at": "2026-12-10T10:00:00Z",
					"content": "<p>Kubernetes platform</p>",
					"location": {"name": "Bengaluru"},
					"metadata": null
				}
			],
			"meta": {"total": 2}
		}`))
	}))
	defer srv.Close()

	board := "acme"
	adapter := NewGreenhouseAdapter(srv.URL, srv.Client())
	jobs, err := adapter.FetchJobs(context.Background(), domain.Company{
		ID:              uuid.New(),
		Name:            "Acme",
		ATSType:         domain.ATSGreenhouse,
		BoardIdentifier: &board,
	})
	if err != nil {
		t.Fatalf("FetchJobs failed: %v", err)
	}
	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobs))
	}
	j0 := jobs[0]
	if j0.Source.ExternalJobID != "1001" || j0.Job.WorkMode != domain.WorkModeRemote {
		t.Fatalf("unexpected first job normalization: %+v", j0.Job)
	}
	if !strings.Contains(j0.Job.Description, "distributed & cloud systems") {
		t.Fatalf("expected unescaped HTML content, got %q", j0.Job.Description)
	}
	if j0.Job.StipendAmount != nil || j0.Job.StipendCurrency != nil {
		t.Fatalf("unknown stipend must remain nil")
	}
}

func TestLeverAdapterPaginationAndOptionalFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v0/postings/acme" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
		if skip == 0 {
			// Return 100 items to trigger second page fetch
			w.Write([]byte(`[`))
			for i := 0; i < 100; i++ {
				if i > 0 {
					w.Write([]byte(`,`))
				}
				_, _ = w.Write([]byte(`{
					"id": "lever-` + strconv.Itoa(i) + `",
					"text": "SRE Intern",
					"hostedUrl": "https://jobs.lever.co/acme/lever-` + strconv.Itoa(i) + `",
					"applyUrl": "https://jobs.lever.co/acme/lever-` + strconv.Itoa(i) + `/apply",
					"createdAt": 1700000000000,
					"workplaceType": "hybrid",
					"descriptionPlain": "Reliability engineering",
					"categories": {"commitment": "Internship", "location": "Bengaluru", "team": "SRE"}
				}`))
			}
			w.Write([]byte(`]`))
			return
		}
		// Page 2 returns 1 item with nil categories & salaryRange
		_, _ = w.Write([]byte(`[
			{
				"id": "lever-final",
				"text": "DevOps Intern",
				"hostedUrl": "https://jobs.lever.co/acme/lever-final",
				"applyUrl": "https://jobs.lever.co/acme/lever-final/apply",
				"createdAt": 1700000001000,
				"workplaceType": "unspecified",
				"descriptionPlain": "CI/CD pipelines",
				"categories": null,
				"salaryRange": {"min": 60000, "max": 80000, "currency": "INR", "interval": "per-month"}
			}
		]`))
	}))
	defer srv.Close()

	board := "acme"
	adapter := NewLeverAdapter(srv.URL, srv.Client())
	jobs, err := adapter.FetchJobs(context.Background(), domain.Company{
		ID:              uuid.New(),
		Name:            "Acme",
		ATSType:         domain.ATSLever,
		BoardIdentifier: &board,
	})
	if err != nil {
		t.Fatalf("FetchJobs failed: %v", err)
	}
	if len(jobs) != 101 {
		t.Fatalf("expected 101 paginated jobs, got %d", len(jobs))
	}
	if jobs[0].Job.WorkMode != domain.WorkModeHybrid || jobs[0].Job.JobType != domain.JobTypeInternship {
		t.Fatalf("unexpected lever normalization on first job")
	}
	last := jobs[100].Job
	if last.StipendAmount == nil || *last.StipendAmount != 60000 || *last.StipendCurrency != "INR" || *last.StipendPeriod != domain.StipendMonthly {
		t.Fatalf("expected parsed salaryRange on last job, got %+v", last)
	}
}

func TestAshbyAdapterFixture(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/posting-api/job-board/acme" || r.URL.Query().Get("includeCompensation") != "true" {
			t.Fatalf("unexpected request: %s", r.URL.String())
		}
		_, _ = w.Write([]byte(`{
			"apiVersion": "1",
			"jobs": [
				{
					"id": "ashby-1",
					"title": "Infrastructure & Cloud Intern",
					"department": "Infra",
					"employmentType": "Intern",
					"location": "Remote",
					"secondaryLocations": [{"location": "Pune"}],
					"isListed": true,
					"isRemote": true,
					"workplaceType": "Remote",
					"publishedAt": "2026-12-05T00:00:00Z",
					"jobUrl": "https://jobs.ashbyhq.com/acme/ashby-1",
					"applyUrl": "https://jobs.ashbyhq.com/acme/ashby-1/application",
					"descriptionPlain": "Distributed systems & cloud infra",
					"shouldDisplayCompensationOnJobPostings": true,
					"compensation": {
						"compensationTiers": [
							{
								"components": [
									{"compensationType": "Salary", "interval": "1_MONTH", "currencyCode": "INR", "minValue": 75000, "maxValue": 90000}
								]
							}
						]
					}
				},
				{
					"id": "ashby-hidden",
					"title": "Unlisted Role",
					"isListed": false
				}
			]
		}`))
	}))
	defer srv.Close()

	board := "acme"
	adapter := NewAshbyAdapter(srv.URL, srv.Client())
	jobs, err := adapter.FetchJobs(context.Background(), domain.Company{
		ID:              uuid.New(),
		Name:            "Acme",
		ATSType:         domain.ATSAshby,
		BoardIdentifier: &board,
	})
	if err != nil {
		t.Fatalf("FetchJobs failed: %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("expected 1 listed job, got %d", len(jobs))
	}
	j := jobs[0].Job
	if j.WorkMode != domain.WorkModeRemote || j.JobType != domain.JobTypeInternship {
		t.Fatalf("unexpected ashby workMode/jobType: %s / %s", j.WorkMode, j.JobType)
	}
	if j.StipendAmount == nil || *j.StipendAmount != 75000 || *j.StipendPeriod != domain.StipendMonthly {
		t.Fatalf("expected parsed compensation tier, got %v", j.StipendAmount)
	}
}

func TestGenericCareersAdapterJSONLDAndAntiBotRejection(t *testing.T) {
	// 1) JSON-LD JobPosting page
	jsonLDSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<!doctype html><html><head>
		<script type="application/ld+json">
		{
			"@context": "https://schema.org/",
			"@type": "JobPosting",
			"title": "Distributed Systems Intern",
			"description": "<p>Build consensus engines in Go.</p>",
			"url": "/careers/jobs/dist-sys-intern",
			"datePosted": "2026-12-01",
			"employmentType": "INTERN",
			"jobLocationType": "TELECOMMUTE",
			"jobLocation": {"address": {"addressLocality": "Bengaluru", "addressCountry": "IN"}}
		}
		</script>
		</head><body></body></html>`))
	}))
	defer jsonLDSrv.Close()

	careersURL := jsonLDSrv.URL + "/careers"
	adapter := NewGenericCareersAdapter(jsonLDSrv.Client())
	jobs, err := adapter.FetchJobs(context.Background(), domain.Company{
		ID:         uuid.New(),
		Name:       "GenericCo",
		ATSType:    domain.ATSGeneric,
		CareersURL: &careersURL,
	})
	if err != nil {
		t.Fatalf("GenericCareersAdapter failed: %v", err)
	}
	if len(jobs) != 1 || jobs[0].Job.Title != "Distributed Systems Intern" || jobs[0].Job.JobType != domain.JobTypeInternship {
		t.Fatalf("unexpected JSON-LD parsed job: %+v", jobs)
	}

	// 2) Anti-bot / CAPTCHA wall MUST return ErrUnsupportedSource without bypass
	wallSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><body><div>Please verify you are human</div><div class="g-recaptcha"></div></body></html>`))
	}))
	defer wallSrv.Close()

	wallURL := wallSrv.URL + "/careers"
	_, err = adapter.FetchJobs(context.Background(), domain.Company{
		ID:         uuid.New(),
		Name:       "WalledCo",
		ATSType:    domain.ATSGeneric,
		CareersURL: &wallURL,
	})
	if !errors.Is(err, ErrUnsupportedSource) {
		t.Fatalf("expected ErrUnsupportedSource on anti-bot wall, got %v", err)
	}
}
