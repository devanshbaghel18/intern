package normalization

import (
	"testing"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

func TestDedupeKeyCanonicalization(t *testing.T) {
	compID := uuid.New()
	k1 := DedupeKey(compID, "  Backend   Engineering Intern ", "HTTPS://Boards.Greenhouse.io/acme/jobs/123/?utm_source=linkedin&gh_src=abc#apply")
	k2 := DedupeKey(compID, "backend engineering intern", "https://boards.greenhouse.io/acme/jobs/123")
	if k1 != k2 {
		t.Fatalf("expected identical dedupe keys across casing/tracking params, got %s vs %s", k1, k2)
	}

	k3 := DedupeKey(compID, "Frontend Engineering Intern", "https://boards.greenhouse.io/acme/jobs/123")
	if k1 == k3 {
		t.Fatalf("different titles must produce different dedupe keys")
	}
}

func TestStripHTMLAndBroadEngineeringRoles(t *testing.T) {
	raw := "&lt;p&gt;Build &amp; scale distributed systems.&lt;/p&gt;&lt;ul&gt;&lt;li&gt;Go &amp; K8s&lt;/li&gt;&lt;/ul&gt;"
	plain := StripHTML(raw)
	if plain != "Build & scale distributed systems. Go & K8s" {
		t.Fatalf("unexpected StripHTML output: %q", plain)
	}

	engineeringTitles := []string{
		"Software Engineering Intern",
		"Backend Engineering Intern",
		"Infrastructure Intern",
		"Site Reliability Engineering (SRE) Intern",
		"DevOps & Cloud Intern",
		"Platform Engineering Intern",
		"Systems Engineering Intern",
		"Production Engineer Intern",
		"Developer Tools (DevTools) Intern",
		"Distributed Systems Intern",
	}
	for _, title := range engineeringTitles {
		if !IsEngineeringRole(title) {
			t.Fatalf("expected engineering role to match: %s", title)
		}
	}

	nonEng := []string{
		"Account Executive Intern",
		"Technical Recruiter",
		"Sales Engineer",
		"Marketing Coordinator",
	}
	for _, title := range nonEng {
		if IsEngineeringRole(title) {
			t.Fatalf("expected non-engineering role to be excluded: %s", title)
		}
	}
}

func TestNormalizeWorkModeAndJobType(t *testing.T) {
	if NormalizeWorkMode("Remote") != domain.WorkModeRemote {
		t.Fatalf("expected remote")
	}
	if NormalizeWorkMode("Hybrid") != domain.WorkModeHybrid {
		t.Fatalf("expected hybrid")
	}
	if NormalizeWorkMode("OnSite") != domain.WorkModeOnsite {
		t.Fatalf("expected onsite")
	}
	if NormalizeWorkMode("unspecified") != domain.WorkModeUnknown {
		t.Fatalf("expected unknown")
	}
	if NormalizeJobType("Backend Intern", "FullTime") != domain.JobTypeInternship {
		t.Fatalf("expected internship when title contains Intern")
	}
}
