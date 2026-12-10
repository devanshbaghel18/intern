#!/usr/bin/env node
import http from "node:http";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const pagesDir = path.join(__dirname, "pages");

const STATIC_ROUTES = {
  "/": "index.html",
  "/single-page-form": "single-page-form.html",
  "/multi-step-form": "multi-step-form.html",
  "/dropdowns-radios": "dropdowns-radios.html",
  "/pdf-upload": "pdf-upload.html",
  "/missing-required-fields": "missing-required-fields.html",
  "/unknown-required-fields": "unknown-required-fields.html",
  "/captcha-gate": "captcha-gate.html",
};

const FIXTURE_REFS = {
  "single-page": "APP-SINGLE-001",
  "multi-step": "APP-MULTI-002",
  "dropdowns-radios": "APP-DR-003",
  "pdf-upload": "APP-PDF-004",
  "missing-required": "APP-MISSING-005",
  "unknown-required": "APP-UNKNOWN-006",
  "captcha": "APP-CAPTCHA-007",
};

function escapeHtml(str) {
  return String(str)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function readBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    let total = 0;
    req.on("data", (c) => {
      total += c.length;
      if (total > 10 * 1024 * 1024) {
        reject(new Error("payload too large"));
        req.destroy();
        return;
      }
      chunks.push(c);
    });
    req.on("end", () => resolve(Buffer.concat(chunks)));
    req.on("error", reject);
  });
}

function extractMultipartFields(buf, contentType) {
  const match = /boundary=([^;]+)/i.exec(contentType);
  if (!match) return { fields: {}, fileName: "", fileHeaderBytes: null };
  const boundary = "--" + match[1].replace(/^"|"$/g, "");
  const raw = buf.toString("latin1");
  const parts = raw.split(boundary).slice(1, -1);
  const fields = {};
  let fileName = "";
  let fileHeaderBytes = null;

  for (const part of parts) {
    const sepIdx = part.indexOf("\r\n\r\n");
    if (sepIdx === -1) continue;
    const headers = part.slice(0, sepIdx);
    let body = part.slice(sepIdx + 4);
    if (body.endsWith("\r\n")) body = body.slice(0, -2);
    const nameMatch = /name="([^"]+)"/.exec(headers);
    if (!nameMatch) continue;
    const fieldName = nameMatch[1];
    const fnMatch = /filename="([^"]*)"/.exec(headers);
    if (fnMatch) {
      fileName = path.basename(fnMatch[1]);
      fileHeaderBytes = Buffer.from(body.slice(0, 16), "latin1");
    } else {
      fields[fieldName] = body;
    }
  }
  return { fields, fileName, fileHeaderBytes };
}

export function createFixtureServer() {
  return http.createServer(async (req, res) => {
    let u;
    try {
      u = new URL(req.url || "/", "http://127.0.0.1");
    } catch {
      res.writeHead(400, { "Content-Type": "text/plain" });
      res.end("invalid request URL");
      return;
    }
    const pathname = u.pathname;

    if (req.method === "GET" && pathname === "/healthz") {
      res.writeHead(200, { "Content-Type": "application/json" });
      res.end('{"status":"ok"}');
      return;
    }

    if (req.method === "GET" && STATIC_ROUTES[pathname]) {
      const htmlContent = fs.readFileSync(path.join(pagesDir, STATIC_ROUTES[pathname]), "utf8");
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(htmlContent);
      return;
    }

    if (req.method === "GET" && pathname === "/unexpected-redirect") {
      res.writeHead(302, { Location: "https://evil-phishing.example.com/login" });
      res.end();
      return;
    }

    if (req.method === "GET" && pathname === "/local-ssrf-redirect") {
      res.writeHead(302, { Location: "http://169.254.169.254/latest/meta-data/" });
      res.end();
      return;
    }

    if (req.method === "GET" && pathname === "/slow-timeout") {
      const rawDelay = u.searchParams.get("delay_ms");
      let delayMs = rawDelay === null || rawDelay.trim() === "" ? 5000 : Number(rawDelay);
      if (!Number.isFinite(delayMs) || delayMs < 0) delayMs = 5000;
      if (delayMs > 30000) delayMs = 30000;

      const timer = setTimeout(() => {
        if (u.searchParams.get("status") === "504") {
          res.writeHead(504, { "Content-Type": "text/plain" });
          res.end("gateway timeout fixture");
          return;
        }
        res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
        res.end(`<!DOCTYPE html><html><body><h1>Slow response completed after ${delayMs}ms</h1></body></html>`);
      }, delayMs);

      req.on("close", () => clearTimeout(timer));
      return;
    }

    if (req.method === "POST" && pathname === "/submit") {
      try {
        const fixture = u.searchParams.get("fixture") || "single-page";
        const bodyBuf = await readBody(req);
        const ct = req.headers["content-type"] || "";
        let fields = {};
        let fileName = "";
        let fileHeaderBytes = null;

        if (ct.startsWith("multipart/form-data")) {
          ({ fields, fileName, fileHeaderBytes } = extractMultipartFields(bodyBuf, ct));
          if (fileHeaderBytes && !fileHeaderBytes.subarray(0, 5).equals(Buffer.from("%PDF-"))) {
            res.writeHead(400, { "Content-Type": "text/plain" });
            res.end("uploaded resume must be a valid PDF (%PDF- magic bytes missing)");
            return;
          }
          if (fixture === "pdf-upload" && !fileName) {
            res.writeHead(400, { "Content-Type": "text/plain" });
            res.end("missing required PDF resume file");
            return;
          }
        } else {
          const params = new URLSearchParams(bodyBuf.toString("utf8"));
          for (const [k, v] of params.entries()) fields[k] = v;
        }

        if (!String(fields.full_name || "").trim() || !String(fields.email || "").trim()) {
          res.writeHead(400, { "Content-Type": "text/plain" });
          res.end("missing required fields: full_name and email are required");
          return;
        }
        if (
          fixture === "missing-required" &&
          (!String(fields.phone || "").trim() || !String(fields.portfolio_url || "").trim())
        ) {
          res.writeHead(400, { "Content-Type": "text/plain" });
          res.end("missing required fields: phone and portfolio_url are required");
          return;
        }

        const ref = FIXTURE_REFS[fixture] || "APP-GENERIC-999";
        const params = new URLSearchParams({
          ref,
          fixture,
          resume: fileName || "none",
        });
        res.writeHead(303, { Location: `/confirmation?${params.toString()}` });
        res.end();
      } catch (err) {
        res.writeHead(400, { "Content-Type": "text/plain" });
        res.end(err.message || "bad request");
      }
      return;
    }

    if (req.method === "GET" && pathname === "/confirmation") {
      const tmpl = fs.readFileSync(path.join(pagesDir, "confirmation.html"), "utf8");
      const ref = escapeHtml(u.searchParams.get("ref") || "APP-TEST-000");
      const fixture = escapeHtml(u.searchParams.get("fixture") || "generic");
      const resume = escapeHtml(u.searchParams.get("resume") || "none");
      const rendered = tmpl
        .replaceAll("{{REF}}", ref)
        .replaceAll("{{FIXTURE}}", fixture)
        .replaceAll("{{RESUME}}", resume);
      res.writeHead(200, { "Content-Type": "text/html; charset=utf-8" });
      res.end(rendered);
      return;
    }

    res.writeHead(404, { "Content-Type": "text/plain" });
    res.end("Not Found");
  });
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const host = process.env.FIXTURE_HOST || "127.0.0.1";
  const port = Number(process.env.FIXTURE_PORT || "4100");
  const server = createFixtureServer();
  server.listen(port, host, () => {
    console.log(`InternPilot Node browser fixture server listening on http://${host}:${port}`);
  });
}
