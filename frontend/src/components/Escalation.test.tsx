import { beforeEach, describe, it, expect, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { EscalationLimits } from './EscalationLimits';
import { EscalationNote } from './EscalationNote';
import { transformLeaveRequest } from '@/lib/transformers';
import { adminService } from '@/services/admin.service';

vi.mock('@/services/admin.service', () => ({
  adminService: { getEscalationLimits: vi.fn(), setEscalationLimits: vi.fn() },
}));

const wrap = () => render(
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
    <EscalationLimits />
  </QueryClientProvider>,
);

describe('EscalationLimits', () => {
  beforeEach(() => vi.clearAllMocks());

  it('saves the changed limit together with the others', async () => {
    vi.mocked(adminService.getEscalationLimits).mockResolvedValue({ LEAVE: 3, EXPENSE: 2, DISCOUNT: 0 });
    vi.mocked(adminService.setEscalationLimits).mockResolvedValue();
    wrap();
    const save = await screen.findByRole('button', { name: 'Save limits' });
    expect(save).toBeDisabled();
    fireEvent.change(screen.getByLabelText('Leave'), { target: { value: '5' } });
    fireEvent.click(save);
    await waitFor(() => expect(adminService.setEscalationLimits).toHaveBeenCalledWith({ LEAVE: 5, EXPENSE: 2, DISCOUNT: 0 }));
    await waitFor(() => expect(save).toBeDisabled());
    expect(screen.getByLabelText('Leave')).toHaveValue(5);
  });

  it('shows an error line when the limits cannot be loaded', async () => {
    vi.mocked(adminService.getEscalationLimits).mockRejectedValue(new Error('down'));
    wrap();
    expect(await screen.findByText('Could not load the escalation limits.')).toBeInTheDocument();
  });
});

describe('EscalationNote', () => {
  const text = 'Nobody decided this within 3 working days, so it also went to Meera.';

  it('shows what the server said about an escalated request', () => {
    const request = transformLeaveRequest({ id: 1, escalation: { escalated_at: '2026-12-24T12:00:00Z', to: 'Meera', text } });
    render(<EscalationNote escalation={request.escalation} />);
    expect(screen.getByText('Escalated on Dec 24, 2026')).toBeInTheDocument();
    expect(screen.getByText(text)).toBeInTheDocument();
  });

  it('shows nothing for a request that was not escalated', () => {
    const { container } = render(<EscalationNote escalation={transformLeaveRequest({ id: 1 }).escalation} />);
    expect(container).toBeEmptyDOMElement();
  });
});
