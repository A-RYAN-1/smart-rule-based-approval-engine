import { FormEvent, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { useToast } from '@/hooks/use-toast';
import { adminService, type EscalationLimits as Limits } from '@/services/admin.service';

const TYPES = [['LEAVE', 'Leave'], ['EXPENSE', 'Expense'], ['DISCOUNT', 'Discount']] as const;
const QUERY_KEY = ['admin-escalation-limits'];

/** How many working days a request may wait before it also goes to the next approver. */
export function EscalationLimits() {
  const { toast } = useToast();
  const queryClient = useQueryClient();
  const { data, isLoading, isError } = useQuery({ queryKey: QUERY_KEY, queryFn: () => adminService.getEscalationLimits() });
  const [edits, setEdits] = useState<Partial<Record<keyof Limits, string>>>({});

  const save = useMutation({
    mutationFn: (limits: Limits) => adminService.setEscalationLimits(limits),
    onSuccess: (_, limits) => {
      queryClient.setQueryData(QUERY_KEY, limits);
      setEdits({});
      toast({ title: 'Escalation limits saved' });
    },
    onError: () => toast({ title: 'Could not save the escalation limits', variant: 'destructive' }),
  });

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!data) return;
    const value = (type: keyof Limits) => Number(edits[type] ?? data[type]);
    save.mutate({ LEAVE: value('LEAVE'), EXPENSE: value('EXPENSE'), DISCOUNT: value('DISCOUNT') });
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>Escalation</CardTitle>
        <CardDescription>
          A request nobody decides within this many working days also goes to the next approver. 0 turns it off. On day 7 the system rejects it.
        </CardDescription>
      </CardHeader>
      <CardContent>
        {isLoading && <p className="text-sm text-muted-foreground">Loading limits</p>}
        {isError && <p className="text-sm text-destructive">Could not load the escalation limits.</p>}
        {data && (
          <form onSubmit={submit} className="flex flex-wrap items-end gap-4">
            {TYPES.map(([type, label]) => (
              <div key={type} className="w-24 space-y-2">
                <Label htmlFor={`escalation-${type}`}>{label}</Label>
                <Input
                  id={`escalation-${type}`}
                  type="number"
                  min={0}
                  max={6}
                  step={1}
                  required
                  value={edits[type] ?? data[type]}
                  onChange={(e) => setEdits({ ...edits, [type]: e.target.value })}
                />
              </div>
            ))}
            <Button type="submit" disabled={save.isPending || Object.keys(edits).length === 0}>Save limits</Button>
          </form>
        )}
      </CardContent>
    </Card>
  );
}
