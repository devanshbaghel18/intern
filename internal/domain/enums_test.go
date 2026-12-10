package domain

import "testing"

func TestCanTransitionApplication(t *testing.T) {
	valid := []struct {
		from ApplicationStatus
		to   ApplicationStatus
	}{
		{AppStatusPrepared, AppStatusAwaitingApproval},
		{AppStatusAwaitingApproval, AppStatusApproved},
		{AppStatusApproved, AppStatusBrowserQueued},
		{AppStatusBrowserQueued, AppStatusBrowserRunning},
		{AppStatusBrowserRunning, AppStatusSubmitted},
		{AppStatusBrowserRunning, AppStatusNeedsHumanIntervention},
		{AppStatusBrowserRunning, AppStatusAwaitingApproval},
		{AppStatusSubmitted, AppStatusInterview},
		{AppStatusInterview, AppStatusOffer},
	}
	for _, tc := range valid {
		if !CanTransitionApplication(tc.from, tc.to) {
			t.Fatalf("expected valid transition %s -> %s", tc.from, tc.to)
		}
	}

	invalid := []struct {
		from ApplicationStatus
		to   ApplicationStatus
	}{
		{AppStatusPrepared, AppStatusSubmitted},
		{AppStatusRejected, AppStatusApproved},
		{AppStatusOffer, AppStatusSubmitted},
		{AppStatusAwaitingApproval, AppStatusSubmitted},
	}
	for _, tc := range invalid {
		if CanTransitionApplication(tc.from, tc.to) {
			t.Fatalf("expected invalid transition %s -> %s", tc.from, tc.to)
		}
	}
}

func TestQuestionClassificationCanAutoProceed(t *testing.T) {
	if !ClassKnown.CanAutoProceed() || !ClassApproved.CanAutoProceed() {
		t.Fatal("KNOWN and APPROVED must be allowed to auto proceed")
	}
	for _, c := range []QuestionClassification{ClassDraft, ClassUnknown, ClassSensitive, ClassLegal, ClassManual} {
		if c.CanAutoProceed() {
			t.Fatalf("classification %s must not auto proceed", c)
		}
	}
}
