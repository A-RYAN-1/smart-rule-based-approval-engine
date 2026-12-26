export interface Decision {
    type: 'LEAVE' | 'EXPENSE' | 'DISCOUNT';
    id: number;
    submitted_at: string;
    employee: string;
    value: number;
    status: string;
    rule_id: number | null;
    decided_at: string | null;
    decided_by: string;
}

export interface RuleVolume {
    type: Decision['type'];
    rule_id: number | null;
    limit: number | null;
    grade: string | null;
    requests: number;
    auto_approved: number;
}

export interface DecisionReportData {
    from: string;
    to: string;
    summary: {
        requests: number;
        auto_approved: number;
        auto_rate_percent: number;
        by_person: number;
        auto_rejected: number;
        pending: number;
        cancelled: number;
        median_hours: number | null;
        timed: number;
        untimed: number;
    };
    top_rules: RuleVolume[];
    rows: Decision[];
}

export const TYPE_WORD: Record<Decision['type'], string> = { LEAVE: 'Leave', EXPENSE: 'Expense', DISCOUNT: 'Discount' };

export function amountText(type: Decision['type'], value: number): string {
    if (type === 'LEAVE') return `${value} ${value === 1 ? 'day' : 'days'}`;
    if (type === 'EXPENSE') return `Rs ${value.toLocaleString('en-IN')}`;
    return `${value}%`;
}

export function ruleText(rule: RuleVolume): string {
    if (rule.rule_id === null) return `${TYPE_WORD[rule.type]}, no rule matched`;
    const limit = rule.limit === null ? `rule ${rule.rule_id}, limit not recorded` : `up to ${amountText(rule.type, rule.limit)}`;
    return `${TYPE_WORD[rule.type]} ${limit}${rule.grade ? `, grade ${rule.grade}` : ''}`;
}

/** A wait in hours, said the way a person would. */
export function waitText(hours: number): string {
    if (hours < 1) return `${Math.round(hours * 60)} min`;
    if (hours < 48) return `${Math.round(hours * 10) / 10} h`;
    return `${Math.round((hours / 24) * 10) / 10} days`;
}

export const statusWord = (status: string) => status.toLowerCase().replace('_', ' ').replace(/^./, (c) => c.toUpperCase());

/** YYYY-MM-DD in the viewer's own time zone, which the date inputs use. */
export function dayString(date: Date): string {
    const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000);
    return local.toISOString().slice(0, 10);
}
