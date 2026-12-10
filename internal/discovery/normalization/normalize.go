package normalization

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

var (
	htmlTagRe    = regexp.MustCompile(`(?s)<[^>]*>`)
	whitespaceRe = regexp.MustCompile(`\s+`)
)

var trackingQueryParams = map[string]bool{
	"utm_source":   true,
	"utm_medium":   true,
	"utm_campaign": true,
	"utm_term":     true,
	"utm_content":  true,
	"gh_src":       true,
	"lever-source": true,
	"ref":          true,
	"source":       true,
}

var engineeringTitleKeywords = []string{
	"software",
	"swe",
	"backend",
	"back-end",
	"back end",
	"infra",
	"infrastructure",
	"sre",
	"site reliability",
	"devops",
	"cloud",
	"platform",
	"systems",
	"system engineer",
	"production engineer",
	"devtools",
	"dev tools",
	"developer tools",
	"developer experience",
	"distributed systems",
	"full stack",
	"fullstack",
	"full-stack",
	"frontend",
	"front-end",
	"data engineer",
	"ml engineer",
	"machine learning",
	"ai engineer",
	"security engineer",
	"firmware",
	"embedded",
	"compiler",
	"kernel",
	"networking",
	"engineer",
	"developer",
}

var nonEngineeringExclusions = []string{
	"sales engineer",
	"solutions architect",
	"customer success",
	"recruiter",
	"talent acquisition",
	"human resources",
	"account executive",
	"marketing",
	"legal counsel",
	"finance",
	"accounting",
}

// DedupeKey computes the canonical cross-source deduplication key:
// sha256(company_id | normalized_title | canonical_app_url).
func DedupeKey(companyID uuid.UUID, title, applicationURL string) string {
	normTitle := NormalizeTitle(title)
	canonURL := CanonicalizeURL(applicationURL)
	raw := fmt.Sprintf("%s|%s|%s", companyID.String(), normTitle, canonURL)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// ContentHash computes a deterministic SHA-256 hash of normalized job attributes for change detection.
func ContentHash(title, description, applicationURL, locationRaw string, workMode domain.WorkMode, jobType domain.JobType) string {
	raw := strings.Join([]string{
		NormalizeTitle(title),
		CollapseWhitespace(description),
		CanonicalizeURL(applicationURL),
		strings.ToLower(strings.TrimSpace(locationRaw)),
		string(workMode),
		string(jobType),
	}, "|")
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// NormalizeTitle lowercases and collapses whitespace for canonical matching.
func NormalizeTitle(title string) string {
	return strings.ToLower(CollapseWhitespace(title))
}

// CollapseWhitespace trims and collapses runs of whitespace to a single space.
func CollapseWhitespace(s string) string {
	return strings.TrimSpace(whitespaceRe.ReplaceAllString(s, " "))
}

// StripHTML unescapes HTML entities (including double-encoded Greenhouse entities) and removes tags.
func StripHTML(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	unescaped := html.UnescapeString(raw)
	// Handle double-escaped HTML blocks like Greenhouse &lt;p&gt;...
	if strings.Contains(unescaped, "&lt;") || strings.Contains(unescaped, "&gt;") {
		unescaped = html.UnescapeString(unescaped)
	}
	withBreaks := strings.NewReplacer(
		"</p>", "\n",
		"<br>", "\n",
		"<br/>", "\n",
		"<br />", "\n",
		"</li>", "\n",
		"</div>", "\n",
	).Replace(unescaped)
	noTags := htmlTagRe.ReplaceAllString(withBreaks, " ")
	return CollapseWhitespace(html.UnescapeString(noTags))
}

// CanonicalizeURL normalizes scheme/host casing, strips tracking params and trailing slash.
func CanonicalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return strings.ToLower(strings.TrimRight(raw, "/"))
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	if u.Path != "/" {
		u.Path = strings.TrimRight(u.Path, "/")
	}
	q := u.Query()
	for k := range q {
		if trackingQueryParams[strings.ToLower(k)] {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// IsEngineeringRole returns true for broad engineering internship/entry roles
// across Software, Backend, Infra, SRE, DevOps, Cloud, Platform, Systems, Production,
// DevTools, and Distributed Systems, while excluding non-technical roles.
func IsEngineeringRole(title string, extraContext ...string) bool {
	lower := strings.ToLower(CollapseWhitespace(title))
	if lower == "" {
		return false
	}
	for _, excl := range nonEngineeringExclusions {
		if strings.Contains(lower, excl) {
			return false
		}
	}
	for _, kw := range engineeringTitleKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	combined := strings.ToLower(strings.Join(extraContext, " "))
	for _, kw := range engineeringTitleKeywords {
		if strings.Contains(combined, kw) && (strings.Contains(lower, "intern") || strings.Contains(lower, "co-op") || strings.Contains(lower, "fellow")) {
			return true
		}
	}
	return false
}

// ClassifyRoleCategory maps a job title to a normalized engineering role category.
func ClassifyRoleCategory(title string) string {
	lower := strings.ToLower(title)
	switch {
	case strings.Contains(lower, "distributed systems"):
		return "distributed_systems"
	case strings.Contains(lower, "sre") || strings.Contains(lower, "site reliability") || strings.Contains(lower, "production"):
		return "sre_production"
	case strings.Contains(lower, "devops") || strings.Contains(lower, "cloud") || strings.Contains(lower, "infra"):
		return "devops_cloud_infra"
	case strings.Contains(lower, "devtools") || strings.Contains(lower, "dev tools") || strings.Contains(lower, "developer tools") || strings.Contains(lower, "developer experience"):
		return "devtools"
	case strings.Contains(lower, "platform"):
		return "platform_engineering"
	case strings.Contains(lower, "systems") || strings.Contains(lower, "embedded") || strings.Contains(lower, "kernel"):
		return "systems_engineering"
	case strings.Contains(lower, "backend") || strings.Contains(lower, "back-end") || strings.Contains(lower, "back end"):
		return "backend_engineering"
	case strings.Contains(lower, "full stack") || strings.Contains(lower, "fullstack") || strings.Contains(lower, "full-stack"):
		return "fullstack_engineering"
	case strings.Contains(lower, "frontend") || strings.Contains(lower, "front-end"):
		return "frontend_engineering"
	case strings.Contains(lower, "security"):
		return "security_engineering"
	case strings.Contains(lower, "data engineer") || strings.Contains(lower, "ml") || strings.Contains(lower, "ai"):
		return "data_ml_engineering"
	case strings.Contains(lower, "software") || strings.Contains(lower, "swe") || strings.Contains(lower, "developer") || strings.Contains(lower, "engineer"):
		return "software_engineering"
	default:
		return "other"
	}
}

// NormalizeWorkMode maps ATS workplace strings into canonical domain.WorkMode.
func NormalizeWorkMode(raw string) domain.WorkMode {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(lower, "remote"):
		return domain.WorkModeRemote
	case strings.Contains(lower, "hybrid"):
		return domain.WorkModeHybrid
	case strings.Contains(lower, "onsite") || strings.Contains(lower, "on-site") || strings.Contains(lower, "on site") || strings.Contains(lower, "in-person") || strings.Contains(lower, "office"):
		return domain.WorkModeOnsite
	default:
		return domain.WorkModeUnknown
	}
}

// NormalizeJobType maps title and commitment/employmentType into canonical domain.JobType.
func NormalizeJobType(title, rawType string) domain.JobType {
	combined := strings.ToLower(title + " " + rawType)
	switch {
	case strings.Contains(combined, "intern") || strings.Contains(combined, "co-op") || strings.Contains(combined, "coop"):
		return domain.JobTypeInternship
	case strings.Contains(combined, "fulltime") || strings.Contains(combined, "full-time") || strings.Contains(combined, "full time"):
		return domain.JobTypeFullTime
	case strings.Contains(combined, "parttime") || strings.Contains(combined, "part-time") || strings.Contains(combined, "part time"):
		return domain.JobTypePartTime
	case strings.Contains(combined, "contract") || strings.Contains(combined, "temporary"):
		return domain.JobTypeContract
	default:
		return domain.JobTypeUnknown
	}
}

// NormalizeLocations splits raw location strings and extra entries into deduplicated location names.
func NormalizeLocations(raw string, extras ...string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(part string) {
		for _, sub := range strings.FieldsFunc(part, func(r rune) bool {
			return r == ';' || r == '|'
		}) {
			clean := CollapseWhitespace(sub)
			if clean == "" {
				continue
			}
			key := strings.ToLower(clean)
			if !seen[key] {
				seen[key] = true
				out = append(out, clean)
			}
		}
	}
	add(raw)
	for _, e := range extras {
		add(e)
	}
	sort.Strings(out)
	if out == nil {
		return []string{}
	}
	return out
}
