import { normalizeFieldToken, type ATSAdapter } from './adapters/types.js';
import type {
  BrowserApprovedAnswer,
  DetectedField,
  MappingPlan,
  UnknownField,
} from './types.js';

const LABEL_ALIASES: Array<[RegExp, string]> = [
  [/^(full\s*name|your\s*name|candidate\s*name|name)$/i, 'full_name'],
  [/^first\s*name$/i, 'first_name'],
  [/^(last\s*name|surname|family\s*name)$/i, 'last_name'],
  [/^(email|e-mail|email\s*address)$/i, 'email'],
  [/^(phone|phone\s*number|mobile|telephone)$/i, 'phone'],
  [/^(university|school|college|institution)$/i, 'university'],
  [/^(degree|education\s*level)$/i, 'degree'],
  [/^(major|field\s*of\s*study|branch|specialization)$/i, 'major'],
  [/^(graduation\s*year|expected\s*graduation(\s*year)?|grad\s*year)$/i, 'graduation_year'],
  [/^(linkedin|linkedin\s*url|linkedin\s*profile)$/i, 'linkedin_url'],
  [/^(github|github\s*url|github\s*profile)$/i, 'github_url'],
  [/^(portfolio|portfolio\s*url|website|personal\s*website)$/i, 'portfolio_url'],
  [/^(location|city|current\s*location)$/i, 'location'],
];

export class FieldMapper {
  plan(
    fields: DetectedField[],
    candidateFields: Record<string, string>,
    approvedAnswers: BrowserApprovedAnswer[],
    adapter: ATSAdapter
  ): MappingPlan {
    const normalizedCandidate = buildCandidateLookup(candidateFields);
    const answerByKey = new Map<string, BrowserApprovedAnswer>();
    const answerByPrompt = new Map<string, BrowserApprovedAnswer>();

    for (const ans of approvedAnswers) {
      answerByKey.set(normalizeFieldToken(ans.question_key), ans);
      answerByPrompt.set(normalizeFieldToken(ans.question_text), ans);
    }

    const plan: MappingPlan = {
      actions: [],
      unknownRequiredFields: [],
      legalDeclarations: [],
    };

    for (const field of fields) {
      const explicitAnswer = this.findMatchingAnswer(field, answerByKey, answerByPrompt);
      if (explicitAnswer) {
        if (explicitAnswer.classification !== 'KNOWN' && explicitAnswer.classification !== 'APPROVED') {
          this.recordUnmappedIfRequired(field, plan, explicitAnswer.classification === 'LEGAL');
          continue;
        }
        const resolved = this.resolveFieldValue(field, explicitAnswer.answer_text);
        if (resolved !== null) {
          plan.actions.push({
            field,
            sourceKey: `answer:${explicitAnswer.question_key}`,
            value: resolved,
          });
        } else {
          this.recordUnmappedIfRequired(field, plan, field.isLegalOrSensitive);
        }
        continue;
      }

      if (field.isLegalOrSensitive) {
        this.recordUnmappedIfRequired(field, plan, true);
        continue;
      }

      const canonicalKey =
        adapter.resolveCanonicalKey(field) ?? inferCanonicalKey(field);

      if (canonicalKey && normalizedCandidate[canonicalKey]) {
        const resolved = this.resolveFieldValue(field, normalizedCandidate[canonicalKey]);
        if (resolved !== null) {
          plan.actions.push({
            field,
            sourceKey: canonicalKey,
            value: resolved,
          });
          continue;
        }
      }

      this.recordUnmappedIfRequired(field, plan, false);
    }

    return plan;
  }

  private findMatchingAnswer(
    field: DetectedField,
    byKey: Map<string, BrowserApprovedAnswer>,
    byPrompt: Map<string, BrowserApprovedAnswer>
  ): BrowserApprovedAnswer | null {
    const labelClean = cleanLabel(field.label);
    const labelToken = normalizeFieldToken(labelClean);
    const nameToken = normalizeFieldToken(field.name);
    const idToken = normalizeFieldToken(field.id);

    if (nameToken && byKey.has(nameToken)) return byKey.get(nameToken) ?? null;
    if (idToken && byKey.has(idToken)) return byKey.get(idToken) ?? null;
    if (labelToken && byKey.has(labelToken)) return byKey.get(labelToken) ?? null;
    if (labelToken && byPrompt.has(labelToken)) return byPrompt.get(labelToken) ?? null;

    return null;
  }

  private resolveFieldValue(field: DetectedField, rawValue: string): string | null {
    const value = rawValue.trim();
    if (!value) return null;

    if (field.tag === 'select') {
      const lower = value.toLowerCase();
      const match = field.options.find(
        (opt) =>
          opt.value.trim().toLowerCase() === lower ||
          opt.label.trim().toLowerCase() === lower
      );
      return match ? match.value : null;
    }

    if (field.type === 'checkbox') {
      const lower = value.toLowerCase();
      if (['true', 'yes', '1', 'checked'].includes(lower)) return 'true';
      if (['false', 'no', '0', 'unchecked'].includes(lower)) return 'false';
      return null;
    }

    return value;
  }

  private recordUnmappedIfRequired(
    field: DetectedField,
    plan: MappingPlan,
    isLegal: boolean
  ): void {
    if (!field.required) return;
    const entry: UnknownField = {
      field_label: cleanLabel(field.label) || field.name || field.id || 'unnamed_field',
      field_type: field.tag === 'select' ? 'select' : field.type,
      required: true,
    };
    if (isLegal) {
      plan.legalDeclarations.push(entry);
    } else {
      plan.unknownRequiredFields.push(entry);
    }
  }
}

function buildCandidateLookup(raw: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(raw)) {
    const trimmed = v.trim();
    if (trimmed) {
      out[normalizeFieldToken(k)] = trimmed;
    }
  }
  if (out.full_name && (!out.first_name || !out.last_name)) {
    const parts = out.full_name.split(/\s+/).filter(Boolean);
    if (parts.length >= 2) {
      out.first_name = out.first_name || parts[0]!;
      out.last_name = out.last_name || parts.slice(1).join(' ');
    } else if (parts.length === 1) {
      out.first_name = out.first_name || parts[0]!;
    }
  }
  if (!out.full_name && out.first_name && out.last_name) {
    out.full_name = `${out.first_name} ${out.last_name}`;
  }
  return out;
}

function inferCanonicalKey(field: DetectedField): string | null {
  const candidates = [cleanLabel(field.label), field.placeholder, field.name, field.id];
  for (const candidate of candidates) {
    if (!candidate) continue;
    for (const [rx, key] of LABEL_ALIASES) {
      if (rx.test(candidate.trim())) {
        return key;
      }
    }
    const token = normalizeFieldToken(candidate);
    if (token === 'full_name' || token === 'email' || token === 'phone') {
      return token;
    }
  }
  return null;
}

function cleanLabel(label: string): string {
  return label.replace(/\*+/g, '').replace(/\(required\)/gi, '').trim();
}
