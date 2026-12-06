import { describe, it, expect } from 'vitest';
import { changeTitle, describeChange, RuleChange, RuleSnapshot } from './ruleHistory';

const snap = (condition: Record<string, unknown>, active = true): RuleSnapshot => ({
  request_type: 'LEAVE', grade_id: 1, action: 'AUTO_APPROVE', active, condition,
});

const change = (over: Partial<RuleChange>): RuleChange => ({
  id: 1, rule_id: 4, request_type: 'LEAVE', grade_id: 1, change_type: 'UPDATED',
  before: snap({ max_days: 3 }), after: snap({ max_days: 5 }),
  changed_by: 2, changed_by_name: 'Asha', changed_at: '2026-12-06T10:00:00Z', ...over,
});

describe('describeChange', () => {
  it('shows the limit before and after', () => {
    expect(describeChange(change({}))).toEqual(['longest leave: 3 days to 5 days']);
  });

  it('names a switch of the active flag and an unchanged-limit save adds only that', () => {
    const lines = describeChange(change({ before: snap({ max_days: 3 }, true), after: snap({ max_days: 3 }, false) }));
    expect(lines).toEqual(['turned off']);
  });

  it('lists the limit of a created rule and of a deleted one', () => {
    expect(describeChange(change({ change_type: 'CREATED', before: null }))).toEqual(['longest leave set to 5 days']);
    expect(describeChange(change({ change_type: 'DELETED', after: null }))).toEqual(['longest leave was 3 days']);
  });

  it('handles a limit that appears or disappears', () => {
    const lines = describeChange(change({ before: snap({}), after: snap({ max_amount: 5000 }) }));
    expect(lines).toEqual(['largest amount: not set to 5000 rupees']);
  });
});

describe('changeTitle', () => {
  it('names the admin, the verb, the type and the grade', () => {
    expect(changeTitle(change({}))).toBe('Asha changed the Leave rule, grade 1');
    expect(changeTitle(change({ change_type: 'DELETED', request_type: 'EXPENSE' }))).toBe('Asha deleted the Expense rule, grade 1');
  });

  it('does not show an empty name when the account was removed', () => {
    expect(changeTitle(change({ changed_by: null, changed_by_name: '' }))).toBe('A removed account changed the Leave rule, grade 1');
  });
});
