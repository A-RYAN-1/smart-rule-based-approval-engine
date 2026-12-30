import { useQuery } from '@tanstack/react-query';
import { format, parseISO } from 'date-fns';
import { History } from 'lucide-react';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { balanceService, LedgerEntry } from '@/services/balance.service';

const LABEL: Record<LedgerEntry['kind'], string> = {
  OPENING: 'Opening balance',
  ALLOCATION: 'Yearly allowance',
  TAKEN: 'Leave taken',
  RETURNED: 'Leave returned',
};

const day = (value: string) => format(parseISO(value), 'd MMM');

/** Why the leave balance is what it is: each change, newest first. */
export function LeaveHistory() {
  const { data, isLoading, error } = useQuery({
    // Under 'balances', so applying or cancelling leave reloads it with the balance.
    queryKey: ['balances', 'leave-ledger'],
    queryFn: balanceService.getLeaveLedger,
  });

  return (
    <Card>
      <CardHeader className="pb-3">
        <CardTitle className="text-base flex items-center gap-2">
          <History className="h-4 w-4 text-primary" />
          Balance history
        </CardTitle>
      </CardHeader>
      <CardContent>
        {isLoading && <p className="text-sm text-muted-foreground">Loading history</p>}
        {error && <p className="text-sm text-destructive">Could not load the history</p>}
        {data?.length === 0 && <p className="text-sm text-muted-foreground">No changes yet</p>}
        {!!data?.length && (
          <ul className="divide-y max-h-64 overflow-y-auto">
            {data.map((e) => (
              <li key={e.id} className="flex items-center justify-between gap-3 py-2">
                <div className="min-w-0">
                  <p className="text-sm font-medium">{LABEL[e.kind]}</p>
                  <p className="text-xs text-muted-foreground">
                    {e.from_date && e.to_date ? `${day(e.from_date)} to ${day(e.to_date)}, ` : ''}
                    recorded {day(e.created_at)}
                  </p>
                </div>
                <div className="text-right tabular-nums">
                  <p className="text-sm font-semibold">{e.delta > 0 ? `+${e.delta}` : e.delta}</p>
                  <p className="text-xs text-muted-foreground">balance {e.balance_after}</p>
                </div>
              </li>
            ))}
          </ul>
        )}
      </CardContent>
    </Card>
  );
}
