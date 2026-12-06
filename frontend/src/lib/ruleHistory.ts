export interface RuleSnapshot {
  request_type: string;
  grade_id: number;
  action: string;
  active: boolean;
  condition: Record<string, unknown>;
}

export interface RuleChange {
  id: number;
  rule_id: number;
  request_type: 'LEAVE' | 'EXPENSE' | 'DISCOUNT';
  grade_id: number;
  change_type: 'CREATED' | 'UPDATED' | 'DELETED';
  before: RuleSnapshot | null;
  after: RuleSnapshot | null;
  changed_by: number | null;
  changed_by_name: string;
  changed_at: string;
}

const TYPE_LABEL: Record<string, string> = { LEAVE: 'Leave', EXPENSE: 'Expense', DISCOUNT: 'Discount' };

const LIMIT_LABEL: Record<string, string> = {
  max_days: 'longest leave',
  max_amount: 'largest amount',
  max_percent: 'largest discount',
};

const UNIT: Record<string, string> = { max_days: 'days', max_amount: 'rupees', max_percent: 'percent' };

const value = (key: string, v: unknown) => (v === undefined ? 'not set' : `${v} ${UNIT[key] ?? ''}`.trim());

/** One plain line per field that changed, for the rule history list. */
export function describeChange(change: RuleChange): string[] {
  const { before, after } = change;
  if (change.change_type === 'CREATED' && after) {
    return Object.keys(after.condition).map((k) => `${LIMIT_LABEL[k] ?? k} set to ${value(k, after.condition[k])}`);
  }
  if (change.change_type === 'DELETED' && before) {
    return Object.keys(before.condition).map((k) => `${LIMIT_LABEL[k] ?? k} was ${value(k, before.condition[k])}`);
  }
  if (!before || !after) return [];
  const lines: string[] = [];
  for (const k of new Set([...Object.keys(before.condition), ...Object.keys(after.condition)])) {
    if (before.condition[k] !== after.condition[k]) {
      lines.push(`${LIMIT_LABEL[k] ?? k}: ${value(k, before.condition[k])} to ${value(k, after.condition[k])}`);
    }
  }
  if (before.active !== after.active) lines.push(after.active ? 'turned on' : 'turned off');
  if (before.action !== after.action) lines.push(`action: ${before.action} to ${after.action}`);
  return lines;
}

/** The headline of one history entry, without the time. */
export function changeTitle(change: RuleChange): string {
  const who = change.changed_by_name || 'A removed account';
  const rule = `${TYPE_LABEL[change.request_type] ?? change.request_type} rule, grade ${change.grade_id}`;
  const verb = { CREATED: 'added the', UPDATED: 'changed the', DELETED: 'deleted the' }[change.change_type];
  return `${who} ${verb} ${rule}`;
}
