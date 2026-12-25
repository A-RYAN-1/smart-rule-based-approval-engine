import { ArrowUpRight } from 'lucide-react';
import { format } from 'date-fns';
import type { Escalation } from '@/types';

/** Says when a request nobody decided went to the next approver, and to whom. */
export function EscalationNote({ escalation }: { escalation?: Escalation }) {
  if (!escalation) return null;
  return (
    <div className="p-4 rounded-xl bg-muted/30 border border-border/50" data-testid="escalation-note">
      <div className="flex items-start gap-3">
        <ArrowUpRight className="h-5 w-5 text-muted-foreground mt-0.5" aria-hidden="true" />
        <div className="space-y-1">
          <p className="text-xs font-bold uppercase tracking-tight text-muted-foreground">
            Escalated on {format(new Date(escalation.at), 'MMM d, yyyy')}
          </p>
          <p className="text-sm text-foreground/80 leading-relaxed">{escalation.text}</p>
        </div>
      </div>
    </div>
  );
}
