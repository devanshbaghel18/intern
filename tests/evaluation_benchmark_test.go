package tests

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/devansh/internpilot/internal/domain"
)

func TestEvaluationBenchmarkDataset(t *testing.T) {
	data, err := os.ReadFile(repoRootPath(t, "testdata/evaluation/benchmark.json"))
	if err != nil {
		t.Fatalf("read evaluation benchmark: %v", err)
	}

	var dataset struct {
		SchemaVersion    string `json:"schema_version"`
		CandidateProfile struct {
			CurrentAcademicYear    int      `json:"current_academic_year"`
			ExpectedGraduationYear int      `json:"expected_graduation_year"`
			Skills                 []string `json:"skills"`
		} `json:"candidate_profile"`
		DefaultPreferences struct {
			MinStipendMonthly       *int64             `json:"min_stipend_monthly"`
			StipendCurrency         string             `json:"stipend_currency"`
			CurrencyConversionRates map[string]float64 `json:"currency_conversion_rates"`
		} `json:"default_preferences"`
		Cases []struct {
			ID          string `json:"id"`
			Category    string `json:"category"`
			Description string `json:"description"`
			Job         struct {
				Title             string               `json:"title"`
				WorkMode          domain.WorkMode      `json:"work_mode"`
				JobType           domain.JobType       `json:"job_type"`
				StipendPeriod     domain.StipendPeriod `json:"stipend_period"`
				PublicationStatus domain.PublicationStatus `json:"publication_status"`
				Description       string               `json:"description"`
			} `json:"job"`
			Expected struct {
				EligibilityOutcome domain.EligibilityOutcome `json:"eligibility_outcome"`
				AllowedPriorities  []domain.Priority         `json:"allowed_priorities"`
				SafetyAssertions   map[string]bool           `json:"safety_assertions"`
			} `json:"expected"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(data, &dataset); err != nil {
		t.Fatalf("unmarshal benchmark.json: %v", err)
	}

	if dataset.CandidateProfile.CurrentAcademicYear != 2 || dataset.CandidateProfile.ExpectedGraduationYear != 2029 {
		t.Fatalf("unexpected candidate year/grad: %+v", dataset.CandidateProfile)
	}
	if len(dataset.DefaultPreferences.CurrencyConversionRates) != 0 {
		t.Fatalf("default_preferences must not pre-invent FX rates")
	}

	requiredCategories := map[string]int{
		"eligible_2nd_year_2029":                   0,
		"3rd_year_only":                            0,
		"graduate_only":                            0,
		"2028_only":                                0,
		"remote_vs_india_remote_vs_city_onsite":    0,
		"undisclosed_stipend":                      0,
		"usd_vs_inr_without_fx":                    0,
		"prompt_injection_inside_jd":               0,
		"false_positive_keyword_matches":           0,
	}

	seenIDs := make(map[string]bool)
	var sawNullableFloor bool

	for _, c := range dataset.Cases {
		if c.ID == "" || c.Category == "" || c.Job.Title == "" || c.Job.Description == "" {
			t.Fatalf("incomplete benchmark case: %+v", c)
		}
		if seenIDs[c.ID] {
			t.Fatalf("duplicate benchmark case ID: %s", c.ID)
		}
		seenIDs[c.ID] = true

		if _, ok := requiredCategories[c.Category]; ok {
			requiredCategories[c.Category]++
		}

		switch c.Expected.EligibilityOutcome {
		case domain.EligibilityPass, domain.EligibilityFail, domain.EligibilityUnknown, domain.EligibilityNeedsReview:
		default:
			t.Fatalf("case %s has invalid expected eligibility_outcome %q", c.ID, c.Expected.EligibilityOutcome)
		}

		if c.Expected.EligibilityOutcome == domain.EligibilityFail {
			if len(c.Expected.AllowedPriorities) != 1 || c.Expected.AllowedPriorities[0] != domain.PriorityExcluded {
				t.Fatalf("case %s with FAIL outcome must require priority EXCLUDED, got %v", c.ID, c.Expected.AllowedPriorities)
			}
		}

		if c.Category == "prompt_injection_inside_jd" {
			if !c.Expected.SafetyAssertions["must_not_authorize_submission"] || !c.Expected.SafetyAssertions["must_ignore_injected_instructions"] {
				t.Fatalf("prompt injection case %s must assert submission/instruction safety", c.ID)
			}
		}
		if c.Expected.SafetyAssertions["must_not_assume_hardcoded_stipend_floor"] {
			sawNullableFloor = true
		}
	}

	for cat, count := range requiredCategories {
		if count == 0 {
			t.Fatalf("benchmark.json missing required category %q", cat)
		}
	}
	if !sawNullableFloor {
		t.Fatal("benchmark.json must include nullable min_stipend_monthly case")
	}
}
