export type BadgeTone =
  | 'neutral'
  | 'indigo'
  | 'emerald'
  | 'amber'
  | 'rose'
  | 'sky';

export function toneForEligibility(outcome?: string | null): BadgeTone {
  switch (outcome) {
    case 'PASS':
      return 'emerald';
    case 'FAIL':
      return 'rose';
    case 'NEEDS_REVIEW':
    case 'UNKNOWN':
      return 'amber';
    default:
      return 'neutral';
  }
}

export function toneForPriority(priority?: string | null): BadgeTone {
  switch (priority) {
    case 'HIGH':
      return 'indigo';
    case 'MEDIUM':
      return 'sky';
    case 'LOW':
      return 'neutral';
    case 'EXCLUDED':
      return 'rose';
    default:
      return 'neutral';
  }
}

export function toneForApplicationStatus(status?: string | null): BadgeTone {
  switch (status) {
    case 'SUBMITTED':
    case 'INTERVIEW':
    case 'OFFER':
      return 'emerald';
    case 'APPROVED':
    case 'BROWSER_QUEUED':
    case 'BROWSER_RUNNING':
      return 'indigo';
    case 'PREPARED':
    case 'AWAITING_APPROVAL':
      return 'sky';
    case 'NEEDS_HUMAN_INTERVENTION':
      return 'amber';
    case 'REJECTED':
    case 'SUBMISSION_FAILED':
    case 'OUTCOME_REJECTED':
      return 'rose';
    case 'WITHDRAWN':
    default:
      return 'neutral';
  }
}

export function toneForClassification(classification?: string | null): BadgeTone {
  switch (classification) {
    case 'KNOWN':
    case 'APPROVED':
      return 'emerald';
    case 'DRAFT':
      return 'sky';
    case 'UNKNOWN':
    case 'MANUAL':
      return 'amber';
    case 'SENSITIVE':
    case 'LEGAL':
      return 'rose';
    default:
      return 'neutral';
  }
}
