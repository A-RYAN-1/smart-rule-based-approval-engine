import type { ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { format } from 'date-fns';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader } from '@/components/ui/card';
import { Skeleton } from '@/components/ui/skeleton';
import { getHomeCards, type HomeCard } from '@/services/home.service';
import { useAuth } from '@/contexts/AuthContext';

type Row = Record<string, string | number | null>;

const day = (value: Row[string]) => format(new Date(`${value}T00:00:00`), 'd MMM');

const byType = (rows: Row[]) => (
  <dl className="grid grid-cols-3 gap-2">
    {rows.map((r) => (
      <div key={String(r.type)}>
        <dd className="text-2xl font-bold">{r.count}</dd>
        <dt className="text-sm capitalize text-muted-foreground">{r.type}</dt>
      </div>
    ))}
  </dl>
);

const list = (rows: Row[], line: (r: Row) => [string, string]) => (
  <ul className="divide-y divide-border">
    {rows.map((r, i) => {
      const [left, right] = line(r);
      return (
        <li key={i} className="flex justify-between gap-3 py-2 text-sm">
          <span className="min-w-0 break-words font-medium">{left}</span>
          <span className="shrink-0 text-muted-foreground">{right}</span>
        </li>
      );
    })}
  </ul>
);

interface CardSpec {
  title: string;
  empty: string;
  link?: [string, string];
  body: (rows: Row[]) => ReactNode;
}

const specs: Record<string, CardSpec> = {
  my_pending: { title: 'My pending requests', empty: 'Nothing is waiting for a decision.', link: ['/my-requests', 'My requests'], body: byType },
  holidays: { title: 'Upcoming holidays', empty: 'No holiday is coming up.', body: (rows) => list(rows, (r) => [String(r.description), day(r.date)]) },
  inbox: { title: 'Waiting for your approval', empty: 'Your inbox is clear.', link: ['/pending-approvals', 'Review'], body: byType },
  team_away: { title: 'Team away today', empty: 'Everyone in your team is in today.', body: (rows) => list(rows, (r) => [String(r.name), `${day(r.from_date)} to ${day(r.to_date)}`]) },
  open_requests: { title: 'Open requests in the company', empty: 'No request is open.', body: byType },
  joiners_leavers: { title: 'Joiners and leavers, 30 days either side', empty: 'No one is joining or leaving.', body: (rows) => list(rows, (r) => [String(r.name), `${r.kind === 'joiner' ? 'Joins' : 'Leaves'} ${day(r.on_date)}`]) },
  headcount: {
    title: 'Headcount',
    empty: 'No employees yet.',
    body: ([r]) => (
      <p className="text-sm text-muted-foreground">
        <span className="mr-2 text-2xl font-bold text-foreground">{r.active}</span>
        active, {r.left_12_months} left in the last 12 months
      </p>
    ),
  },
  turnaround: {
    title: 'Time to a decision',
    empty: 'No decision has been timed yet.',
    body: ([r]) =>
      r.median_hours === null ? (
        <p className="text-sm text-muted-foreground">No decision has been timed yet.</p>
      ) : (
        <p className="text-sm text-muted-foreground">
          <span className="mr-2 text-2xl font-bold text-foreground">{Math.round(Number(r.median_hours) * 10) / 10} h</span>
          median over {r.decided} decisions by a person, last 12 months
        </p>
      ),
  },
};

function useHomeCards() {
  const { user } = useAuth();
  return useQuery({ queryKey: ['home', user?.id], queryFn: getHomeCards, enabled: !!user });
}

function HomeCardView({ spec, card }: { spec: CardSpec; card: HomeCard }) {
  const rows = card.rows ?? [];
  return (
    <Card>
      <CardHeader className="flex-row items-center justify-between gap-3 space-y-0 pb-2">
        <h2 className="text-base font-semibold">{spec.title}</h2>
        {spec.link && (
          <Button variant="link" asChild className="h-11 shrink-0 px-0">
            <Link to={spec.link[0]}>{spec.link[1]}</Link>
          </Button>
        )}
      </CardHeader>
      <CardContent>
        {card.error ? (
          <p role="alert" className="text-sm text-destructive">This card could not be loaded.</p>
        ) : rows.length === 0 ? (
          <p className="text-sm text-muted-foreground">{spec.empty}</p>
        ) : (
          spec.body(rows)
        )}
      </CardContent>
    </Card>
  );
}

/** A card the API did not send is skipped. */
export function HomeCards({ names }: { names: string[] }) {
  const { data, isPending, isError, refetch } = useHomeCards();

  if (isPending) return <Skeleton className="h-32 w-full" />;
  if (isError) {
    return (
      <div role="alert" className="flex items-center justify-between gap-3 rounded-lg border border-border p-4 text-sm">
        <span>Home cards could not be loaded.</span>
        <Button variant="outline" onClick={() => refetch()}>Try again</Button>
      </div>
    );
  }
  return (
    <>
      {names.filter((n) => data[n]).map((n) => (
        <HomeCardView key={n} spec={specs[n]} card={data[n]} />
      ))}
    </>
  );
}
