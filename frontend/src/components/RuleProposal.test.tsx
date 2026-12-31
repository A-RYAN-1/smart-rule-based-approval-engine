import { describe, it, expect, vi } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { RuleProposal } from './RuleProposal';
import { proposalFromLink } from '@/lib/ruleProposal';
import { ApprovalRule } from '@/types';

vi.mock('@/services/admin.service', () => ({ adminService: { dryRunRule: vi.fn() } }));

const rule = (requestType: ApprovalRule['requestType'], condition: Record<string, number>): ApprovalRule => ({
  id: 1, requestType, condition, action: 'AUTO_APPROVE', priority: 1, isActive: true, gradeId: 2, gradeName: 'Grade 2',
});
const rules = [rule('expense', { max_amount: 10000 })];
const show = (search: string, onConfirm = vi.fn().mockResolvedValue(undefined)) => {
  render(
    <MemoryRouter initialEntries={[`/admin/rules${search}`]}>
      <RuleProposal rules={rules} onConfirm={onConfirm} />
    </MemoryRouter>,
  );
  return onConfirm;
};

describe('RuleProposal', () => {
  it('is absent on the ordinary page', () => {
    show('');
    expect(screen.queryByText('Review a proposed change')).not.toBeInTheDocument();
  });

  it('shows the change and saves only on confirm, then clears the link', async () => {
    const onConfirm = show('?type=EXPENSE&grade=2&limit=12000');
    expect(screen.getByText('EXPENSE rule for Grade 2')).toBeInTheDocument();
    expect(screen.getByText('10000')).toBeInTheDocument();
    expect(screen.getByText('12000')).toBeInTheDocument();
    expect(onConfirm).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: 'Confirm and save' }));
    await waitFor(() => expect(screen.queryByText('Review a proposed change')).not.toBeInTheDocument());
    expect(onConfirm).toHaveBeenCalledWith({
      requestType: 'expense', condition: { max_amount: 12000 }, action: 'AUTO_APPROVE', gradeId: 2, isActive: true,
    });
  });

  it('keeps the change on screen when the save fails', async () => {
    const onConfirm = show('?type=EXPENSE&grade=2&limit=12000', vi.fn().mockRejectedValue(new Error('no')));
    fireEvent.click(screen.getByRole('button', { name: 'Confirm and save' }));
    await waitFor(() => expect(onConfirm).toHaveBeenCalled());
    await waitFor(() => expect(screen.getByRole('button', { name: 'Confirm and save' })).toBeEnabled());
  });

  it('says so when the link makes no sense', () => {
    show('?type=EXPENSE&grade=99&limit=12000');
    expect(screen.getByText(/nothing to review/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Confirm and save' })).not.toBeInTheDocument();
  });
});

describe('proposalFromLink', () => {
  const read = (q: string) => proposalFromLink(new URLSearchParams(q), rules);
  it('refuses bad types, limits and fractional leave', () => {
    for (const q of [
      'type=TRAVEL&grade=2&limit=5', 'type=constructor&grade=2&limit=5', 'type=EXPENSE&grade=2&limit=-1',
      'type=EXPENSE&grade=2&limit=abc', 'type=EXPENSE&grade=2', 'type=LEAVE&grade=2&limit=2.5',
    ]) expect(read(q), q).toBeNull();
  });
  it('has no before value when the grade has no rule of that type', () => {
    expect(read('type=leave&grade=2&limit=4')?.change).toEqual({ field: 'max_days', before: null, after: 4 });
  });
});
