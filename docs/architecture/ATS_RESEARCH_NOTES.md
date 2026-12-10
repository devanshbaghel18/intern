# Verified ATS API & Stack Research Notes (TASK-001)

Verified by T8 (`research`) against live endpoints and package registries:

## 1. Greenhouse Job Board API
- Endpoint: `GET https://boards-api.greenhouse.io/v1/boards/{board}/jobs?content=true`
- Top-level JSON: `{"jobs": [...], "meta": {"total": <int>}}` (no pagination; ignores `per_page`/`page`).
- Key job fields: `id` (int64), `internal_job_id` (int64), `title`, `company_name`, `absolute_url`, `requisition_id` (*string), `updated_at` (ISO-8601), `first_published` (ISO-8601), `application_deadline` (*string), `language`, `education`, `content` (HTML-entity-encoded! Run `html.UnescapeString` before HTML parsing).
- Nested: `location: {"name": string}`, `offices: [...]`, `departments: [...]`, `metadata` (either `null` OR array of `{id, name, value, value_type}` where `value` is polymorphic).

## 2. Lever Postings API
- Endpoint: `GET https://api.lever.co/v0/postings/{company}?mode=json` (EU: `api.eu.lever.co`).
- Top-level JSON: Array of posting objects. Supports `?limit=N&skip=M`.
- Key fields: `id` (UUID string), `text` (title), `hostedUrl`, `applyUrl`, `createdAt` (int64 Unix ms), `country`, `workplaceType` (`"onsite"|"hybrid"|"remote"|"unspecified"`), `description`/`descriptionPlain`, `descriptionBody`/`descriptionBodyPlain`, `opening`/`openingPlain`, `additional`/`additionalPlain`, `lists` (`[{text, content}]`), optional `salaryRange`/`salaryDescription`, `categories` (`{commitment, location, team, department, allLocations}`).

## 3. Ashby Public Job Posting API
- Endpoint: `GET https://api.ashbyhq.com/posting-api/job-board/{board}?includeCompensation=true`
- Top-level JSON: `{"apiVersion": "1", "jobs": [...]}` (no pagination).
- Key fields: `id` (UUID), `title`, `department`, `team`, `employmentType` (`"FullTime"|"Intern"|"Temporary"|...`), `location`, `secondaryLocations`, `address.postalAddress`, `isListed`, `isRemote`, `workplaceType` (`"OnSite"|"Hybrid"|"Remote"`), `publishedAt`, `jobUrl`, `applyUrl`, `descriptionHtml`, `descriptionPlain`, `shouldDisplayCompensationOnJobPostings`.
- Per-job `compensation`: `compensationTierSummary`, `scrapeableCompensationSalarySummary`, `compensationTiers[].components[]` (`compensationType`, `interval`, `currencyCode`, `minValue`, `maxValue`).

## 4. Playwright Docker & Runtime Notes
- Use Debian-based `mcr.microsoft.com/playwright` image (never Alpine/musl) with `shm_size: 2gb` and `--disable-dev-shm-usage`.
- Per-task isolated `browser.newContext()`; avoid `networkidle` if aborting asset routes (`domcontentloaded` + `waitForSelector`).
