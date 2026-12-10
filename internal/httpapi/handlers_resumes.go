package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *apiHandler) handleListResumes(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	items, err := h.store.Resumes().ListResumes(r.Context(), candID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if items == nil {
		items = []domain.ResumeVersion{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *apiHandler) handleUploadResume(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}

	maxSize := h.cfg.MaxResumeSizeBytes
	if maxSize <= 0 {
		maxSize = 10 * 1024 * 1024
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSize+64*1024)
	if err := r.ParseMultipartForm(maxSize); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid multipart form or file exceeds size limit", nil)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "file field is required", nil)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "failed to read uploaded file", nil)
		return
	}
	if int64(len(data)) > maxSize || len(data) < 5 {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "resume file size invalid or exceeds maximum", nil)
		return
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "uploaded file must be a valid PDF (%PDF- signature required)", nil)
		return
	}

	name := strings.TrimSpace(r.FormValue("name"))
	safeFileName := sanitizeFilename(header.Filename)
	if name == "" {
		name = safeFileName
	}

	spec := domain.ResumeSpecialization(strings.TrimSpace(r.FormValue("specialization")))
	if spec == "" {
		spec = domain.ResumeGeneral
	}
	switch spec {
	case domain.ResumeSoftwareEng, domain.ResumeBackendEng, domain.ResumeDevOpsSRE, domain.ResumeGeneral:
	default:
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid resume specialization", nil)
		return
	}

	isDefault, _ := strconv.ParseBool(strings.TrimSpace(r.FormValue("is_default")))

	storageDir, err := filepath.Abs(h.cfg.ResumeStorageDir)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "invalid resume storage directory", nil)
		return
	}
	if err := os.MkdirAll(storageDir, 0o700); err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to prepare private resume storage", nil)
		return
	}

	resumeID := uuid.New()
	diskName := resumeID.String() + ".pdf"
	storagePath := filepath.Join(storageDir, diskName)
	if err := os.WriteFile(storagePath, data, 0o600); err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to store resume file", nil)
		return
	}

	sum := sha256.Sum256(data)
	shaHex := hex.EncodeToString(sum[:])
	now := time.Now().UTC()

	existing, _ := h.store.Resumes().ListResumes(r.Context(), candID)
	versionNum := len(existing) + 1

	resume := &domain.ResumeVersion{
		ID:                resumeID,
		CandidateID:       candID,
		Name:              name,
		Specialization:    spec,
		VersionNumber:     versionNum,
		FileName:          safeFileName,
		StoragePath:       storagePath,
		ContentType:       "application/pdf",
		FileSizeBytes:     int64(len(data)),
		SHA256Hash:        shaHex,
		ExtractedMetadata: []byte(`{}`),
		ExtractionStatus:  "pending",
		IsDefault:         isDefault,
		IsArchived:        false,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	if err := h.store.WithTx(r.Context(), func(tx domain.Store) error {
		if err := tx.Resumes().CreateResume(r.Context(), resume); err != nil {
			return err
		}
		if isDefault {
			return tx.Resumes().SetDefaultResume(r.Context(), candID, resume.ID)
		}
		return nil
	}); err != nil {
		_ = os.Remove(storagePath)
		writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, resume)
}

func (h *apiHandler) handleGetResume(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	res, err := h.store.Resumes().GetResume(r.Context(), id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if res.CandidateID != candID {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type updateResumeRequest struct {
	Name           *string                      `json:"name,omitempty"`
	Specialization *domain.ResumeSpecialization `json:"specialization,omitempty"`
	IsDefault      *bool                        `json:"is_default,omitempty"`
}

func (h *apiHandler) handleUpdateResume(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	var req updateResumeRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid JSON request body", nil)
		return
	}

	res, err := h.store.Resumes().GetResume(r.Context(), id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if res.CandidateID != candID {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		res.Name = strings.TrimSpace(*req.Name)
	}
	if req.Specialization != nil {
		switch *req.Specialization {
		case domain.ResumeSoftwareEng, domain.ResumeBackendEng, domain.ResumeDevOpsSRE, domain.ResumeGeneral:
			res.Specialization = *req.Specialization
		default:
			writeError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", "invalid specialization", nil)
			return
		}
	}
	res.UpdatedAt = time.Now().UTC()

	if err := h.store.WithTx(r.Context(), func(tx domain.Store) error {
		if err := tx.Resumes().UpdateResume(r.Context(), res); err != nil {
			return err
		}
		if req.IsDefault != nil && *req.IsDefault {
			res.IsDefault = true
			return tx.Resumes().SetDefaultResume(r.Context(), candID, res.ID)
		}
		return nil
	}); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *apiHandler) handleDeleteResume(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	if err := h.store.Resumes().ArchiveResume(r.Context(), candID, id); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "archived"})
}

func (h *apiHandler) handleDownloadResume(w http.ResponseWriter, r *http.Request) {
	candID, err := h.getCandidateID(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	id, ok := parseUUIDParam(w, r, chi.URLParam(r, "id"), "id")
	if !ok {
		return
	}
	res, err := h.store.Resumes().GetResume(r.Context(), id)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if res.CandidateID != candID {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}

	baseDir, err := filepath.Abs(h.cfg.ResumeStorageDir)
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "invalid resume storage config", nil)
		return
	}
	targetPath, err := filepath.Abs(filepath.Clean(res.StoragePath))
	if err != nil {
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "invalid resume path", nil)
		return
	}
	rel, err := filepath.Rel(baseDir, targetPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		writeError(w, r, http.StatusForbidden, "FORBIDDEN", "resume path outside private storage root", nil)
		return
	}

	f, err := os.Open(targetPath)
	if err != nil {
		if os.IsNotExist(err) {
			writeDomainError(w, r, domain.ErrNotFound)
			return
		}
		writeError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to open resume", nil)
		return
	}
	defer f.Close()

	safeName := sanitizeFilename(res.FileName)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

func sanitizeFilename(raw string) string {
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "" || base == "." || base == ".." || base == "/" {
		return "resume.pdf"
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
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
