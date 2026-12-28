import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router-dom';
import { HomeCards } from './HomeCards';
import { getHomeCards } from '@/services/home.service';

vi.mock('@/services/home.service', () => ({ getHomeCards: vi.fn() }));
vi.mock('@/contexts/AuthContext', () => ({ useAuth: () => ({ user: { id: 1, role: 'manager' } }) }));

const wrap = () => render(
  <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
    <MemoryRouter><HomeCards names={['my_pending', 'inbox', 'team_away', 'headcount']} /></MemoryRouter>
  </QueryClientProvider>,
);

describe('HomeCards', () => {
  it('draws only the cards sent, with empty and error states', async () => {
    vi.mocked(getHomeCards).mockResolvedValue({
      my_pending: { rows: [{ type: 'leave', count: 2 }], error: false },
      inbox: { rows: null, error: false },
      team_away: { rows: null, error: true },
    });
    wrap();
    expect(await screen.findByText('My pending requests')).toBeInTheDocument();
    expect(screen.getByText('2')).toBeInTheDocument();
    expect(screen.getByText('Your inbox is clear.')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('This card could not be loaded.');
    expect(screen.queryByText('Headcount')).not.toBeInTheDocument();
  });

  // Row shapes copied from what GET /api/home sends for the cards that carry dates.
  it('writes the dates of holidays, people away, joiners and leavers', async () => {
    vi.mocked(getHomeCards).mockResolvedValue({
      holidays: { rows: [{ date: '2027-01-01', description: 'New Year' }], error: false },
      team_away: { rows: [{ name: 'Ann', from_date: '2026-12-28', to_date: '2026-12-29' }], error: false },
      joiners_leavers: { rows: [{ name: 'Priya', kind: 'joiner', date: '2026-12-22' }], error: false },
    });
    render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter><HomeCards names={['holidays', 'team_away', 'joiners_leavers']} /></MemoryRouter>
      </QueryClientProvider>,
    );
    expect(await screen.findByText('Joins 22 Dec')).toBeInTheDocument();
    expect(screen.getByText('28 Dec to 29 Dec')).toBeInTheDocument();
    expect(screen.getByText('1 Jan')).toBeInTheDocument();
  });

  it('offers a retry when the request fails', async () => {
    vi.mocked(getHomeCards).mockRejectedValue(new Error('down'));
    wrap();
    expect(await screen.findByRole('button', { name: 'Try again' })).toBeInTheDocument();
  });
});
