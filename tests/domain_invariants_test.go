package tests

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

func TestTerminalStatesCannotTransition(t *testing.T) {
	allStatuses := []domain.ApplicationStatus{
		domain.AppStatusPrepared,
		domain.AppStatusAwaitingApproval,
		domain.AppStatusApproved,
		domain.AppStatusRejected,
		domain.AppStatusBrowserQueued,
		domain.AppStatusBrowserRunning,
		domain.AppStatusNeedsHumanIntervention,
		domain.AppStatusSubmitted,
		domain.AppStatusSubmissionFailed,
		domain.AppStatusInterview,
		domain.AppStatusOffer,
		domain.AppStatusOutcomeRejected,
		domain.AppStatusWithdrawn,
	}

	terminal := []domain.ApplicationStatus{
		domain.AppStatusRejected,
		domain.AppStatusOffer,
		domain.AppStatusOutcomeRejected,
		domain.AppStatusWithdrawn,
	}

	for _, from := range terminal {
		for _, to := range allStatuses {
			if domain.CanTransitionApplication(from, to) {
				t.Fatalf("terminal state %s must not transition to %s", from, to)
			}
		}
	}
}

func TestSensitiveFieldsNeverSerializeToJSON(t *testing.T) {
	u := domain.User{
		ID:           uuid.New(),
		Email:        "candidate@example.edu",
		PasswordHash: "$argon2id$secret_hash_value",
		Role:         "owner",
	}
	ub, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ub), "secret_hash_value") {
		t.Fatal("User.PasswordHash leaked in JSON serialization")
	}

	sess := domain.AuthSession{
		ID:        uuid.New(),
		UserID:    u.ID,
		TokenHash: "sha256_secret_session_token",
		ExpiresAt: time.Now().Add(time.Hour),
	}
	sb, err := json.Marshal(sess)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(sb), "sha256_secret_session_token") {
		t.Fatal("AuthSession.TokenHash leaked in JSON serialization")
	}

	res := domain.ResumeVersion{
		ID:          uuid.New(),
		CandidateID: u.ID,
		Name:        "Backend Resume",
		StoragePath: "/var/private/resumes/secret_internal_path.pdf",
	}
	rb, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rb), "secret_internal_path") {
		t.Fatal("ResumeVersion.StoragePath leaked in JSON serialization")
	}

	authz := domain.SubmissionAuthorization{
		ID:        uuid.New(),
		TokenHash: "sha256_secret_authz_token",
		ExpiresAt: time.Now().Add(15 * time.Minute),
	}
	ab, err := json.Marshal(authz)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ab), "sha256_secret_authz_token") {
		t.Fatal("SubmissionAuthorization.TokenHash leaked in JSON serialization")
	}
}

func TestPreferencesMinStipendIsNullable(t *testing.T) {
	prefs := domain.Preferences{
		ID:                      uuid.New(),
		CandidateID:             uuid.New(),
		MinStipendMonthly:       nil,
		StipendCurrency:         "INR",
		CurrencyConversionRates: map[string]float64{},
	}
	b, err := json.Marshal(prefs)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"min_stipend_monthly":null`) {
		t.Fatalf("expected nullable min_stipend_monthly:null, got %s", string(b))
	}
}
