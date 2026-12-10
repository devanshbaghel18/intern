package resume

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

const DefaultMaxResumeSizeBytes = 10 * 1024 * 1024

var pdfLiteralTextRe = regexp.MustCompile(`\(([^()\\]*(?:\\.[^()\\]*)*)\)\s*Tj`)

// ExtractionMetadata captures PDF extraction results and explicit uncertainties.
type ExtractionMetadata struct {
	PDFVersion    string   `json:"pdf_version,omitempty"`
	PageMarkers   int      `json:"page_markers"`
	Encrypted     bool     `json:"encrypted"`
	Compressed    bool     `json:"compressed"`
	Uncertainties []string `json:"uncertainties"`
}

// Manager handles immutable PDF storage, categorization, extraction, and job-resume matching.
type Manager struct {
	store      domain.ResumeStore
	storageDir string
	maxBytes   int64
	nowFn      func() time.Time
}

// NewManager constructs a resume Manager.
func NewManager(store domain.ResumeStore, storageDir string, maxBytes int64) *Manager {
	if maxBytes <= 0 {
		maxBytes = DefaultMaxResumeSizeBytes
	}
	return &Manager{
		store:      store,
		storageDir: storageDir,
		maxBytes:   maxBytes,
		nowFn:      time.Now,
	}
}

// Upload validates, hashes, extracts metadata from, and privately stores an immutable PDF resume.
func (m *Manager) Upload(ctx context.Context, candidateID uuid.UUID, name string, spec domain.ResumeSpecialization, fileName string, data []byte, isDefault bool) (*domain.ResumeVersion, error) {
	if len(data) < 5 || int64(len(data)) > m.maxBytes {
		return nil, fmt.Errorf("%w: resume size invalid or exceeds %d bytes", domain.ErrInvalidInput, m.maxBytes)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, fmt.Errorf("%w: file must begin with %%PDF- signature", domain.ErrInvalidInput)
	}
	if spec == "" {
		spec = domain.ResumeGeneral
	}
	switch spec {
	case domain.ResumeSoftwareEng, domain.ResumeBackendEng, domain.ResumeDevOpsSRE, domain.ResumeGeneral:
	default:
		return nil, fmt.Errorf("%w: invalid specialization %q", domain.ErrInvalidInput, spec)
	}

	absDir, err := filepath.Abs(m.storageDir)
	if err != nil {
		return nil, fmt.Errorf("resolve resume storage dir: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o700); err != nil {
		return nil, fmt.Errorf("create private resume dir: %w", err)
	}

	id := uuid.New()
	storagePath := filepath.Join(absDir, id.String()+".pdf")
	if err := os.WriteFile(storagePath, data, 0o600); err != nil {
		return nil, fmt.Errorf("write private resume file: %w", err)
	}

	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])

	extractedText, meta, status := ExtractPDFTextAndMetadata(data)
	metaBytes, _ := json.Marshal(meta)

	existing, _ := m.store.ListResumes(ctx, candidateID)
	versionNum := len(existing) + 1
	cleanName := sanitizeFilename(fileName)
	if strings.TrimSpace(name) == "" {
		name = cleanName
	}

	now := m.nowFn().UTC()
	rv := &domain.ResumeVersion{
		ID:                id,
		CandidateID:       candidateID,
		Name:              strings.TrimSpace(name),
		Specialization:    spec,
		VersionNumber:     versionNum,
		FileName:          cleanName,
		StoragePath:       storagePath,
		ContentType:       "application/pdf",
		FileSizeBytes:     int64(len(data)),
		SHA256Hash:        shaHex,
		ExtractedText:     extractedText,
		ExtractedMetadata: metaBytes,
		ExtractionStatus:  status,
		IsDefault:         isDefault,
		IsArchived:        false,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	if err := m.store.CreateResume(ctx, rv); err != nil {
		_ = os.Remove(storagePath)
		return nil, err
	}
	if isDefault {
		_ = m.store.SetDefaultResume(ctx, candidateID, rv.ID)
	}
	return rv, nil
}

// ExtractPDFTextAndMetadata inspects raw PDF bytes and extracts literal text operators cleanly,
// transparently flagging encrypted, FlateDecode-compressed, or empty streams in uncertainties.
func ExtractPDFTextAndMetadata(data []byte) (*string, ExtractionMetadata, string) {
	meta := ExtractionMetadata{
		Uncertainties: []string{},
	}
	if len(data) >= 8 && bytes.HasPrefix(data, []byte("%PDF-")) {
		lineEnd := bytes.IndexAny(data[:minInt(len(data), 16)], "\r\n")
		if lineEnd > 5 {
			meta.PDFVersion = string(data[5:lineEnd])
		}
	}
	meta.PageMarkers = bytes.Count(data, []byte("/Type /Page"))
	if bytes.Contains(data, []byte("/Encrypt")) {
		meta.Encrypted = true
		meta.Uncertainties = append(meta.Uncertainties, "PDF appears encrypted; text extraction skipped")
		return nil, meta, "failed"
	}
	if bytes.Contains(data, []byte("/FlateDecode")) {
		meta.Compressed = true
	}

	matches := pdfLiteralTextRe.FindAllSubmatch(data, -1)
	var parts []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		txt := unescapePDFLiteral(string(m[1]))
		if strings.TrimSpace(txt) != "" {
			parts = append(parts, txt)
		}
	}

	if len(parts) == 0 {
		if meta.Compressed {
			meta.Uncertainties = append(meta.Uncertainties, "Compressed PDF streams require external PDF parser; text could not be extracted inline")
		} else {
			meta.Uncertainties = append(meta.Uncertainties, "No extractable text operators found (possible scanned image PDF)")
		}
		return nil, meta, "partial"
	}

	joined := strings.Join(parts, " ")
	if meta.Compressed {
		meta.Uncertainties = append(meta.Uncertainties, "Some compressed PDF streams may not be included in inline extraction")
		return &joined, meta, "partial"
	}
	return &joined, meta, "completed"
}

// SelectionResult explains why a specific ResumeVersion was chosen for a job.
type SelectionResult struct {
	Resume         *domain.ResumeVersion
	TargetCategory domain.ResumeSpecialization
	Reason         string
}

// SelectBestResume picks the optimal non-archived resume version for a job based on
// role specialization, falling back to default -> general -> latest version.
func SelectBestResume(resumes []domain.ResumeVersion, job domain.Job) SelectionResult {
	var active []domain.ResumeVersion
	for _, r := range resumes {
		if !r.IsArchived {
			active = append(active, r)
		}
	}
	if len(active) == 0 {
		return SelectionResult{Reason: "no active resumes uploaded"}
	}

	target := InferJobSpecialization(job)
	// 1. Exact specialization match (preferring default or highest version)
	var best *domain.ResumeVersion
	for i := range active {
		r := &active[i]
		if r.Specialization != target {
			continue
		}
		if best == nil || (r.IsDefault && !best.IsDefault) || r.VersionNumber > best.VersionNumber {
			best = r
		}
	}
	if best != nil {
		return SelectionResult{
			Resume:         best,
			TargetCategory: target,
			Reason:         fmt.Sprintf("matched specialization %s (version %d)", target, best.VersionNumber),
		}
	}

	// 2. Fallback to software_engineering if backend was desired, or general
	if target == domain.ResumeBackendEng || target == domain.ResumeDevOpsSRE {
		for i := range active {
			r := &active[i]
			if r.Specialization == domain.ResumeSoftwareEng {
				return SelectionResult{
					Resume:         r,
					TargetCategory: target,
					Reason:         fmt.Sprintf("fallback to %s for %s role", r.Specialization, target),
				}
			}
		}
	}

	// 3. Explicit default resume
	for i := range active {
		if active[i].IsDefault {
			return SelectionResult{
				Resume:         &active[i],
				TargetCategory: target,
				Reason:         "fallback to candidate default resume",
			}
		}
	}

	// 4. General or latest version
	for i := range active {
		if active[i].Specialization == domain.ResumeGeneral {
			return SelectionResult{
				Resume:         &active[i],
				TargetCategory: target,
				Reason:         "fallback to general resume",
			}
		}
	}
	latest := &active[0]
	for i := range active {
		if active[i].VersionNumber > latest.VersionNumber {
			latest = &active[i]
		}
	}
	return SelectionResult{
		Resume:         latest,
		TargetCategory: target,
		Reason:         "fallback to latest uploaded resume version",
	}
}

// InferJobSpecialization maps a job's title, category, and skills to a ResumeSpecialization.
func InferJobSpecialization(job domain.Job) domain.ResumeSpecialization {
	var parts []string
	parts = append(parts, job.Title)
	if job.NormalizedRoleCategory != nil {
		parts = append(parts, *job.NormalizedRoleCategory)
	}
	parts = append(parts, job.RequiredSkills...)
	combined := strings.ToLower(strings.Join(parts, " "))

	switch {
	case strings.Contains(combined, "devops") || strings.Contains(combined, "sre") ||
		strings.Contains(combined, "site reliability") || strings.Contains(combined, "infra") ||
		strings.Contains(combined, "kubernetes") || strings.Contains(combined, "terraform") ||
		strings.Contains(combined, "cloud"):
		return domain.ResumeDevOpsSRE
	case strings.Contains(combined, "backend") || strings.Contains(combined, "back-end") ||
		strings.Contains(combined, "distributed systems") || strings.Contains(combined, "systems") ||
		strings.Contains(combined, "api") || strings.Contains(combined, "microservice"):
		return domain.ResumeBackendEng
	case strings.Contains(combined, "software") || strings.Contains(combined, "swe") ||
		strings.Contains(combined, "developer") || strings.Contains(combined, "fullstack"):
		return domain.ResumeSoftwareEng
	default:
		return domain.ResumeGeneral
	}
}

func unescapePDFLiteral(s string) string {
	return strings.NewReplacer(`\(`, "(", `\)`, ")", `\\`, `\`, `\n`, " ", `\r`, " ").Replace(s)
}

func sanitizeFilename(raw string) string {
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "" || base == "." || base == ".." || base == "/" {
		return "resume.pdf"
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "._")
	if out == "" {
		out = "resume"
	}
	if !strings.HasSuffix(strings.ToLower(out), ".pdf") {
		out += ".pdf"
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
