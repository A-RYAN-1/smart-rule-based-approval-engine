import { ApprovalRule } from '@/types';
import { RuleDraft } from '@/services/admin.service';

const LIMIT_FIELD = new Map([
  ['LEAVE', 'max_days'],
  ['EXPENSE', 'max_amount'],
  ['DISCOUNT', 'max_percent'],
]);

/**
 * Reads a proposed rule from a link such as /admin/rules?type=EXPENSE&grade=2&limit=12000, which the
 * MCP server hands out. Anything but the three known fields is ignored, and a link that does not
 * name a real grade and a positive limit gives null. The server checks the rule again on save.
 */
export function proposalFromLink(params: URLSearchParams, rules: ApprovalRule[]): RuleDraft | null {
  const type = params.get('type')?.toUpperCase() ?? '';
  const field = LIMIT_FIELD.get(type);
  const gradeId = Number(params.get('grade'));
  const limit = Number(params.get('limit'));
  const ofGrade = rules.filter((r) => r.gradeId === gradeId);
  if (!field || ofGrade.length === 0 || !Number.isFinite(limit) || limit <= 0) return null;
  if (type === 'LEAVE' && !Number.isInteger(limit)) return null;

  const saved = ofGrade.find((r) => r.requestType === type.toLowerCase())?.condition;
  const before = saved && typeof saved === 'object' ? (saved as Record<string, unknown>)[field] : undefined;
  return {
    rule: { request_type: type, grade_id: gradeId, condition: { [field]: limit }, action: 'AUTO_APPROVE' },
    grade_name: ofGrade[0].gradeName ?? `Grade ${gradeId}`,
    change: { field, before: typeof before === 'number' ? before : null, after: limit },
    prompt_version: '',
  };
}
