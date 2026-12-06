import { useQuery } from '@tanstack/react-query';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { adminService } from '@/services/admin.service';
import { changeTitle, describeChange } from '@/lib/ruleHistory';

const SHOWN = 20;

/** The newest rule edits: who changed which limit, when, from what to what. */
export function RuleHistory() {
  const { data, isLoading, isError } = useQuery({
    // Under the admin-rules key, so saving a rule refreshes this list too.
    queryKey: ['admin-rules', 'history'],
    queryFn: () => adminService.getRuleHistory(SHOWN, 0),
  });

  return (
    <Card>
      <CardHeader>
        <CardTitle>Change history</CardTitle>
        <CardDescription>Who changed which limit, newest first. Saving a rule without a change adds nothing.</CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading && <p className="text-sm text-muted-foreground">Loading history</p>}
        {isError && <p className="text-sm text-destructive">Could not load the history.</p>}
        {data && data.length === 0 && <p className="text-sm text-muted-foreground">No rule has been changed yet.</p>}
        {data && data.length > 0 && (
          <ol className="divide-y">
            {data.map((change) => (
              <li key={change.id} className="space-y-1 py-3 first:pt-0 last:pb-0">
                <div className="flex flex-col gap-1 sm:flex-row sm:items-baseline sm:justify-between">
                  <p className="text-sm font-medium">{changeTitle(change)}</p>
                  <time className="text-xs text-muted-foreground" dateTime={change.changed_at}>
                    {new Date(change.changed_at).toLocaleString()}
                  </time>
                </div>
                <ul className="text-sm text-muted-foreground">
                  {describeChange(change).map((line) => (
                    <li key={line}>{line}</li>
                  ))}
                </ul>
              </li>
            ))}
          </ol>
        )}
      </CardContent>
    </Card>
  );
}
