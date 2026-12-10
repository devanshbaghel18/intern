package eligibility

import (
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/domain"
)

func baseCandidate() (domain.CandidateProfile, domain.Preferences, []domain.CandidateFact) {
	profile := domain.CandidateProfile{
		FullName:               "Aarav Sharma",
		Location:               "Bengaluru",
		University:             "IIIT",
		Degree:                 "B.Tech",
		Major:                  "CSE",
		CurrentAcademicYear:    2,
		ExpectedGraduationYear: 2028,
		Skills:                 []string{"Go", "PostgreSQL", "Docker"},
	}
	minStipend := int64(20000)
	prefs := domain.Preferences{
		MinStipendMonthly:       &minStipend,
		StipendCurrency:         "INR",
		AllowUndisclosedStipend: false,
		AllowUnpaid:             false,
		CurrencyConversionRates: map[string]float64{},
		PreferredCities:         []string{"Bengaluru", "Noida", "Delhi"},
		AllowedWorkModes:        []domain.WorkMode{domain.WorkModeRemote, domain.WorkModeHybrid, domain.WorkModeOnsite},
		AcceptedGraduationYears: []int{2028},
		CurrentAcademicYear:     2,
		MinRelevanceScore:       60,
	}
	facts := []domain.CandidateFact{
		{
			Category:           domain.FactSkill,
			FactKey:            "Go",
			FactValue:          "REST APIs",
			VerificationStatus: domain.FactVerified,
		},
	}
	return profile, prefs, facts
}

func TestAcademicParser(t *testing.T) {
	tests := []struct {
		name          string
		title         string
		desc          string
		wantYears     []int
		wantGradYears []int
		wantGradOnly  bool
		wantEnrolled  bool
	}{
		{
			name:         "sophomore and 2nd year",
			title:        "Software Engineering Intern",
			desc:         "Open to 2nd-year / sophomore students currently enrolled in B.Tech CSE.",
			wantYears:    []int{2},
			wantEnrolled: true,
		},
		{
			name:      "penultimate and junior standing",
			title:     "SWE Intern",
			desc:      "Applicants must be in their penultimate year (rising junior or 3rd year).",
			wantYears: []int{3},
		},
		{
			name:         "graduate only",
			title:        "Research Intern",
			desc:         "This role is graduate-only (Master's or PhD only).",
			wantGradOnly: true,
		},
		{
			name:          "graduation year 2028 vs 2029",
			title:         "Backend Intern",
			desc:          "Class of 2028 graduating in 2028.",
			wantGradYears: []int{2028},
		},
		{
			name:  "false positive keywords ignored",
			title: "Junior Software Engineer Intern",
			desc:  "Build ISO 2029 compliant pipelines and 2028-bit encryption. Requires 0-1 years of experience.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sig := ParseAcademicEligibility(tc.title, tc.desc)
			if sig.GraduateOnly != tc.wantGradOnly {
				t.Fatalf("GraduateOnly = %v, want %v", sig.GraduateOnly, tc.wantGradOnly)
			}
			if sig.CurrentlyEnrolled != tc.wantEnrolled {
				t.Fatalf("CurrentlyEnrolled = %v, want %v", sig.CurrentlyEnrolled, tc.wantEnrolled)
			}
			if len(sig.EligibleAcademicYears) != len(tc.wantYears) {
				t.Fatalf("EligibleAcademicYears = %v, want %v", sig.EligibleAcademicYears, tc.wantYears)
			}
			for i := range tc.wantYears {
				if sig.EligibleAcademicYears[i] != tc.wantYears[i] {
					t.Fatalf("EligibleAcademicYears[%d] = %d, want %d", i, sig.EligibleAcademicYears[i], tc.wantYears[i])
				}
			}
			if len(sig.EligibleGraduationYears) != len(tc.wantGradYears) {
				t.Fatalf("EligibleGraduationYears = %v, want %v", sig.EligibleGraduationYears, tc.wantGradYears)
			}
			for i := range tc.wantGradYears {
				if sig.EligibleGraduationYears[i] != tc.wantGradYears[i] {
					t.Fatalf("EligibleGraduationYears[%d] = %d, want %d", i, sig.EligibleGraduationYears[i], tc.wantGradYears[i])
				}
			}
		})
	}
}

func TestStipendNormalizer(t *testing.T) {
	_, prefs, _ := baseCandidate()
	inr := "INR"
	usd := "USD"
	monthly := domain.StipendMonthly
	annually := domain.StipendAnnually
	hourly := domain.StipendHourly
	unpaid := domain.StipendUnpaid

	amt30k := int64(30000)
	res := EvaluateStipend(domain.Job{StipendAmount: &amt30k, StipendCurrency: &inr, StipendPeriod: &monthly}, prefs)
	if res.Outcome != domain.EligibilityPass || *res.MonthlyAmountInTarget != 30000 {
		t.Fatalf("INR monthly failed: %+v", res)
	}

	amt6L := int64(600000)
	res = EvaluateStipend(domain.Job{StipendAmount: &amt6L, StipendCurrency: &inr, StipendPeriod: &annually}, prefs)
	if res.Outcome != domain.EligibilityPass || *res.MonthlyAmountInTarget != 50000 {
		t.Fatalf("INR annual failed: %+v", res)
	}

	// USD without user-configured FX rate must return NEEDS_REVIEW, never invent rate.
	amtUSD := int64(24000)
	res = EvaluateStipend(domain.Job{StipendAmount: &amtUSD, StipendCurrency: &usd, StipendPeriod: &annually}, prefs)
	if res.Outcome != domain.EligibilityNeedsReview {
		t.Fatalf("expected NEEDS_REVIEW for USD without FX, got %+v", res)
	}

	// USD with configured FX rate succeeds.
	prefsWithFX := prefs
	prefsWithFX.CurrencyConversionRates = map[string]float64{"USD": 84.0}
	amtHourlyUSD := int64(20)
	res = EvaluateStipend(domain.Job{StipendAmount: &amtHourlyUSD, StipendCurrency: &usd, StipendPeriod: &hourly}, prefsWithFX)
	if res.Outcome != domain.EligibilityPass || *res.MonthlyAmountInTarget != 20*160*84 {
		t.Fatalf("USD hourly with FX failed: %+v", res)
	}

	// Unpaid rejected when AllowUnpaid == false.
	res = EvaluateStipend(domain.Job{StipendPeriod: &unpaid}, prefs)
	if res.Outcome != domain.EligibilityFail {
		t.Fatalf("expected FAIL for unpaid, got %+v", res)
	}

	// Undisclosed stipend returns NEEDS_REVIEW when AllowUndisclosedStipend == false.
	res = EvaluateStipend(domain.Job{}, prefs)
	if res.Outcome != domain.EligibilityNeedsReview {
		t.Fatalf("expected NEEDS_REVIEW for undisclosed stipend, got %+v", res)
	}

	// Nullable MinStipendMonthly == nil allows lower stipend when disclosed.
	prefsNoFloor := prefs
	prefsNoFloor.MinStipendMonthly = nil
	amt10k := int64(10000)
	res = EvaluateStipend(domain.Job{StipendAmount: &amt10k, StipendCurrency: &inr, StipendPeriod: &monthly}, prefsNoFloor)
	if res.Outcome != domain.EligibilityPass {
		t.Fatalf("expected PASS when MinStipendMonthly is nil, got %+v", res)
	}
}

func TestLocationReasoner(t *testing.T) {
	profile, prefs, _ := baseCandidate()

	cases := []struct {
		name string
		job  domain.Job
		want domain.EligibilityOutcome
	}{
		{
			name: "fully remote",
			job:  domain.Job{WorkMode: domain.WorkModeRemote, LocationRaw: ptr("Fully Remote - Anywhere")},
			want: domain.EligibilityPass,
		},
		{
			name: "remote India",
			job:  domain.Job{WorkMode: domain.WorkModeRemote, LocationRaw: ptr("Remote - India")},
			want: domain.EligibilityPass,
		},
		{
			name: "remote US fails India candidate",
			job:  domain.Job{WorkMode: domain.WorkModeRemote, LocationRaw: ptr("Remote - US only")},
			want: domain.EligibilityFail,
		},
		{
			name: "Bangalore alias matches Bengaluru",
			job:  domain.Job{WorkMode: domain.WorkModeHybrid, NormalizedLocations: []string{"Bangalore, India"}},
			want: domain.EligibilityPass,
		},
		{
			name: "Noida matches preferred cities",
			job:  domain.Job{WorkMode: domain.WorkModeOnsite, NormalizedLocations: []string{"Noida"}},
			want: domain.EligibilityPass,
		},
		{
			name: "New Delhi matches Delhi",
			job:  domain.Job{WorkMode: domain.WorkModeHybrid, NormalizedLocations: []string{"New Delhi"}},
			want: domain.EligibilityPass,
		},
		{
			name: "San Francisco onsite fails",
			job:  domain.Job{WorkMode: domain.WorkModeOnsite, NormalizedLocations: []string{"San Francisco"}},
			want: domain.EligibilityFail,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chk := EvaluateLocation(tc.job, profile, prefs)
			if chk.Outcome != tc.want {
				t.Fatalf("got %s (%s), want %s", chk.Outcome, chk.Reason, tc.want)
			}
		})
	}
}

func TestEvaluateAllElevenFilters(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	profile, prefs, facts := baseCandidate()
	inr := "INR"
	monthly := domain.StipendMonthly
	amt := int64(35000)
	future := now.Add(72 * time.Hour)
	exp0 := 0

	eligibleJob := domain.Job{
		Title:                    "Backend Engineering Intern",
		Description:              "Currently enrolled B.Tech CSE 2nd-year / sophomore intern. Class of 2028.",
		WorkMode:                 domain.WorkModeHybrid,
		JobType:                  domain.JobTypeInternship,
		NormalizedLocations:      []string{"Bengaluru"},
		StipendAmount:            &amt,
		StipendCurrency:          &inr,
		StipendPeriod:            &monthly,
		RequiredExperienceMonths: &exp0,
		RequiredSkills:           []string{"Go", "PostgreSQL"},
		Deadline:                 &future,
		PublicationStatus:        domain.PubStatusActive,
	}

	res := Evaluate(now, eligibleJob, profile, prefs, facts)
	if len(res.Checks) != 11 {
		t.Fatalf("expected 11 requirement checks, got %d", len(res.Checks))
	}
	if res.Outcome != domain.EligibilityPass {
		t.Fatalf("expected PASS, got %s (rejections=%v unknowns=%v)", res.Outcome, res.RejectionReasons, res.UnknownConditions)
	}

	// Closed publication status must FAIL.
	closedJob := eligibleJob
	closedJob.PublicationStatus = domain.PubStatusClosed
	resClosed := Evaluate(now, closedJob, profile, prefs, facts)
	if resClosed.Outcome != domain.EligibilityFail {
		t.Fatalf("expected FAIL for closed job, got %s", resClosed.Outcome)
	}

	// Expired deadline must FAIL.
	past := now.Add(-24 * time.Hour)
	expiredJob := eligibleJob
	expiredJob.Deadline = &past
	resExpired := Evaluate(now, expiredJob, profile, prefs, facts)
	if resExpired.Outcome != domain.EligibilityFail {
		t.Fatalf("expected FAIL for expired deadline, got %s", resExpired.Outcome)
	}

	// Unknown posting metadata must NEVER silently become PASS.
	sparseJob := domain.Job{
		Title:             "Software Intern",
		Description:       "Work with our engineering team.",
		JobType:           domain.JobTypeInternship,
		PublicationStatus: domain.PubStatusActive,
	}
	resSparse := Evaluate(now, sparseJob, profile, prefs, facts)
	if resSparse.Outcome == domain.EligibilityPass {
		t.Fatalf("sparse job with unknown requirements silently returned PASS: %+v", resSparse)
	}
}

func ptr(s string) *string { return &s }
