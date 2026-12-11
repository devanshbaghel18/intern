package resume

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/devansh/internpilot/internal/domain"
)

func buildTestDOCX(t *testing.T, documentXML string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	ct, err := zw.Create("[Content_Types].xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = ct.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"></Types>`))

	doc, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = doc.Write([]byte(documentXML))

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestValidateResumeBytesPDFAndDOCX(t *testing.T) {
	mime, safe, sha, err := ValidateResumeBytes("../../evil.pdf", []byte("%PDF-1.4\n(Go PostgreSQL) Tj"), 1024*1024)
	if err != nil {
		t.Fatalf("PDF validation failed: %v", err)
	}
	if mime != MimePDF || safe != "evil.pdf" || sha == "" {
		t.Fatalf("unexpected PDF result: mime=%q safe=%q sha=%q", mime, safe, sha)
	}

	docxBytes := buildTestDOCX(t, `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Built Go and PostgreSQL services</w:t></w:r></w:p></w:body></w:document>`)
	mime, safe, _, err = ValidateResumeBytes("resume.docx", docxBytes, 1024*1024)
	if err != nil {
		t.Fatalf("DOCX validation failed: %v", err)
	}
	if mime != MimeDOCX || safe != "resume.docx" {
		t.Fatalf("unexpected DOCX result: mime=%q safe=%q", mime, safe)
	}

	text, _, err := ExtractDocumentText(MimeDOCX, docxBytes)
	if err != nil || !strings.Contains(text, "Built Go and PostgreSQL services") {
		t.Fatalf("ExtractDocumentText DOCX failed: text=%q err=%v", text, err)
	}

	// Reject spoofed non-PDF/non-DOCX bytes.
	if _, _, _, err := ValidateResumeBytes("fake.pdf", []byte("#!/bin/sh\nrm -rf /"), 1024*1024); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for spoofed file, got %v", err)
	}
}
