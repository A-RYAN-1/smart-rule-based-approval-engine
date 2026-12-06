import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RuleHistory } from './RuleHistory';
import { adminService } from '@/services/admin.service';

vi.mock('@/services/admin.service', () => ({
  adminService: { getRuleHistory: vi.fn() },
}));

const wrap = () => render(
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
    <RuleHistory />
  </QueryClientProvider>,
);

describe('RuleHistory', () => {
  it('lists who changed which limit', async () => {
    vi.mocked(adminService.getRuleHistory).mockResolvedValue([{
      id: 1, rule_id: 4, request_type: 'EXPENSE', grade_id: 2, change_type: 'UPDATED',
      before: { request_type: 'EXPENSE', grade_id: 2, action: 'AUTO_APPROVE', active: true, condition: { max_amount: 5000 } },
      after: { request_type: 'EXPENSE', grade_id: 2, action: 'AUTO_APPROVE', active: true, condition: { max_amount: 8000 } },
      changed_by: 2, changed_by_name: 'Asha', changed_at: '2026-12-06T10:00:00Z',
    }]);
    wrap();
    expect(await screen.findByText('Asha changed the Expense rule, grade 2')).toBeInTheDocument();
    expect(screen.getByText('largest amount: 5000 rupees to 8000 rupees')).toBeInTheDocument();
  });

  it('says so when nothing has changed yet', async () => {
    vi.mocked(adminService.getRuleHistory).mockResolvedValue([]);
    wrap();
    expect(await screen.findByText('No rule has been changed yet.')).toBeInTheDocument();
  });

  it('shows an error line when the history cannot be loaded', async () => {
    vi.mocked(adminService.getRuleHistory).mockRejectedValue(new Error('down'));
    wrap();
    expect(await screen.findByText('Could not load the history.')).toBeInTheDocument();
  });
});
