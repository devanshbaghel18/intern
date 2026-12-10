# InternPilot Browser Test Fixtures

Local deterministic HTML fixtures and dual Go / Node.js HTTP servers for verifying `browser-worker` Playwright adapters and safety guards (`ALLOW_LOCAL_TEST_FIXTURES=true`).

## Running the Fixture Server

### Go
```bash
go run ./testdata/browser-fixtures/cmd -addr 127.0.0.1:4100
```

### Node.js
```bash
node ./testdata/browser-fixtures/server.mjs
# or customize host/port:
FIXTURE_HOST=127.0.0.1 FIXTURE_PORT=4100 node ./testdata/browser-fixtures/server.mjs
```

## Endpoints
- `GET /healthz` — health check (`{"status":"ok"}`)
- `GET /` — index of all fixtures
- `GET /single-page-form` — standard single-page application form + PDF upload
- `GET /multi-step-form` — 3-step application wizard
- `GET /dropdowns-radios` — `<select>` dropdowns & `<input type="radio">` controls
- `GET /pdf-upload` — dedicated PDF upload & filename verification form
- `GET /missing-required-fields` — form with required inputs intentionally omitted by incomplete candidate payloads
- `GET /unknown-required-fields` — unknown, sensitive, and legal attestation fields (`NEEDS_INTERVENTION`)
- `GET /captcha-gate` — reCAPTCHA / Turnstile gate (`CAPTCHA_DETECTED`)
- `GET /unexpected-redirect` — 302 redirect to `https://evil-phishing.example.com/login` (`UNEXPECTED_REDIRECT`)
- `GET /local-ssrf-redirect` — 302 redirect to `http://169.254.169.254/latest/meta-data/` (anti-SSRF check)
- `GET /slow-timeout?delay_ms=5000` — configurable slow endpoint for timeout & non-retry verification
- `POST /submit` — validates required fields and `%PDF-` magic bytes, redirects `303` to `/confirmation`
- `GET /confirmation` — confirmation page displaying reference ID and uploaded resume filename
