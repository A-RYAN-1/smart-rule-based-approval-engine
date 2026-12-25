import api, { unwrap, RawAllRequests, RawRecord } from '@/lib/api';
import { Holiday, ApprovalRule, StatusDistribution, RequestTypeReport, LeaveRequest, ExpenseRequest, DiscountRequest, DashboardSummary } from '@/types';
import { RuleChange } from '@/lib/ruleHistory';
import { transformHoliday, transformApprovalRule, transformLeaveRequest, transformExpenseRequest, transformDiscountRequest } from '@/lib/transformers';

/** A proposed rule from the drafting endpoint. Nothing is saved until confirmed. */
export interface RuleDraft {
    rule: { request_type: string; grade_id: number; condition: Record<string, number>; action: string };
    grade_name: string;
    change: { field: string; before: number | null; after: number };
    prompt_version: string;
}

/** What a draft rule would decide, from POST /admin/rules/dry-run. Nothing is saved. */
export type DryRunOutcome = 'AUTO_APPROVED' | 'NEEDS_APPROVAL';

export interface RuleDryRun {
    current_condition: Record<string, number> | null;
    draft_condition: Record<string, number>;
    rows: { value: number; source: 'sample' | 'history'; current: DryRunOutcome; draft: DryRunOutcome }[];
    summary: { history_total: number; current_auto: number; draft_auto: number; newly_auto: number; no_longer_auto: number };
}

/** Working days per request type before an undecided request is escalated; 0 is off. */
export type EscalationLimits = Record<'LEAVE' | 'EXPENSE' | 'DISCOUNT', number>;

export const adminService = {
    // Holidays
    async getHolidays(limit = 10, offset = 0): Promise<Holiday[]> {
        const response = await api.get<unknown>(`/admin/holidays?limit=${limit}&offset=${offset}`);
        const data = unwrap<RawRecord[]>(response.data);
        return Array.isArray(data) ? data.map(transformHoliday) : [];
    },

    async addHoliday(payload: { date: string; description: string }): Promise<void> {
        await api.post<unknown>('/admin/holidays', payload);
    },

    async deleteHoliday(id: number): Promise<void> {
        await api.delete(`/admin/holidays/${id}`);
    },

    // Rules
    async getRules(limit = 10, offset = 0): Promise<ApprovalRule[]> {
        const response = await api.get<unknown>(`/admin/rules?limit=${limit}&offset=${offset}`);
        const data = unwrap<RawRecord[]>(response.data);
        return Array.isArray(data) ? data.map(transformApprovalRule) : [];
    },

    async addRule(rule: Partial<ApprovalRule>): Promise<void> {
        const apiPayload = {
            request_type: (rule.requestType || 'LEAVE').toUpperCase(),
            condition: rule.condition,
            action: rule.action,
            grade_id: rule.gradeId || 1,
            active: rule.isActive ?? true
        };
        await api.post('/admin/rules', apiPayload);
    },

    async updateRule(id: number, rule: Partial<ApprovalRule>): Promise<void> {
        const apiPayload = {
            request_type: (rule.requestType || 'LEAVE').toUpperCase(),
            condition: rule.condition,
            action: rule.action,
            grade_id: rule.gradeId || 1,
            active: rule.isActive ?? true
        };
        await api.put(`/admin/rules/${id}`, apiPayload);
    },

    async ruleDraftingEnabled(): Promise<boolean> {
        const response = await api.get<unknown>('/admin/rules/draft/status');
        return unwrap<{ enabled?: boolean }>(response.data).enabled === true;
    },

    async draftRule(sentence: string): Promise<RuleDraft> {
        const response = await api.post<unknown>('/admin/rules/draft', { sentence });
        return unwrap<RuleDraft>(response.data);
    },

    async dryRunRule(rule: RuleDraft['rule'], values: number[]): Promise<RuleDryRun> {
        const response = await api.post<unknown>('/admin/rules/dry-run', {
            request_type: rule.request_type,
            grade_id: rule.grade_id,
            condition: rule.condition,
            values,
        });
        return unwrap<RuleDryRun>(response.data);
    },

    async getRuleHistory(limit = 20, offset = 0): Promise<RuleChange[]> {
        const response = await api.get<unknown>(`/admin/rules/history?limit=${limit}&offset=${offset}`);
        const data = unwrap<RuleChange[]>(response.data);
        return Array.isArray(data) ? data : [];
    },

    async getEscalationLimits(): Promise<EscalationLimits> {
        const response = await api.get<unknown>('/admin/escalation-limits');
        return unwrap<EscalationLimits>(response.data);
    },

    async setEscalationLimits(limits: EscalationLimits): Promise<void> {
        await api.put('/admin/escalation-limits', limits);
    },

    async deleteRule(id: number): Promise<void> {
        await api.delete(`/admin/rules/${id}`);
    },

    // Reports
    async getDashboardSummary(): Promise<DashboardSummary> {
        const response = await api.get<unknown>('/reports/dashboard');
        return unwrap<DashboardSummary>(response.data);
    },

    async getStatusDistribution(): Promise<StatusDistribution> {
        const response = await api.get<unknown>('/admin/reports/request-status-distribution');
        return unwrap<StatusDistribution>(response.data);
    },

    async getRequestsByType(): Promise<RequestTypeReport[]> {
        const response = await api.get<unknown>('/admin/reports/requests-by-type');
        const data = unwrap<RequestTypeReport[]>(response.data);
        return Array.isArray(data) ? data : [];
    },

    // System
    async runAutoReject(): Promise<void> {
        await api.post('/system/run-auto-reject');
    },

    async getPendingAllRequests(limit = 10, offset = 0): Promise<{
        leaves: LeaveRequest[];
        expenses: ExpenseRequest[];
        discounts: DiscountRequest[];
        total: number;
    }> {
        const response = await api.get<unknown>(`/pending/all?limit=${limit}&offset=${offset}`);
        const data = unwrap<RawAllRequests>(response.data);
        return {
            leaves: (data.leave_request || []).map(transformLeaveRequest),
            expenses: (data.expense_request || []).map(transformExpenseRequest),
            discounts: (data.discount_request || []).map(transformDiscountRequest),
            total: data.total || 0
        };
    },

    async getMyAllRequests(limit = 10, offset = 0): Promise<{
        leaves: LeaveRequest[];
        expenses: ExpenseRequest[];
        discounts: DiscountRequest[];
        total: number;
    }> {
        const response = await api.get<unknown>(`/my-requests/all?limit=${limit}&offset=${offset}`);
        const data = unwrap<RawAllRequests>(response.data);
        return {
            leaves: (data.leave_request || []).map(transformLeaveRequest),
            expenses: (data.expense_request || []).map(transformExpenseRequest),
            discounts: (data.discount_request || []).map(transformDiscountRequest),
            total: data.total || 0
        };
    }
};
