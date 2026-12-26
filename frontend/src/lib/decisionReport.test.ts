import { describe, expect, it } from 'vitest';
import { amountText, ruleText, statusWord, waitText } from './decisionReport';

describe('decision report words', () => {
    it('names a rule by what it allows', () => {
        expect(ruleText({ type: 'LEAVE', rule_id: 1, limit: 3, grade: 'STANDARD', requests: 1, auto_approved: 1 })).toBe('Leave up to 3 days, grade STANDARD');
        expect(ruleText({ type: 'EXPENSE', rule_id: null, limit: null, grade: null, requests: 1, auto_approved: 0 })).toBe('Expense, no rule matched');
        expect(ruleText({ type: 'LEAVE', rule_id: 1, limit: null, grade: null, requests: 2, auto_approved: 1 })).toBe('Leave rule 1, limit not recorded');
        expect(amountText('EXPENSE', 125000)).toBe('Rs 1,25,000');
    });
    it('says waits and statuses plainly', () => {
        expect(waitText(0.5)).toBe('30 min');
        expect(waitText(5.25)).toBe('5.3 h');
        expect(waitText(72)).toBe('3 days');
        expect(statusWord('AUTO_APPROVED')).toBe('Auto approved');
    });
});
