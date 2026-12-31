import { useState } from 'react';
import { Button } from '@/components/ui/button';
import { RuleDraft } from '@/services/admin.service';
import { RequestType } from '@/types';
import { RuleDryRun } from '@/components/RuleDryRun';

const FIELD_LABEL: Record<string, string> = {
  max_days: 'Longest leave (working days)',
  max_amount: 'Largest amount (rupees)',
  max_percent: 'Largest discount (percent)',
};

export interface ConfirmedRule {
  requestType: RequestType;
  condition: Record<string, number>;
  action: 'AUTO_APPROVE';
  gradeId: number;
  isActive: boolean;
}

interface RuleReviewProps {
  draft: RuleDraft;
  /** Saves the rule through the ordinary rules endpoint. */
  onConfirm: (rule: ConfirmedRule) => Promise<void>;
  /** Called after a save and on Discard. */
  onDone: () => void;
}

/** A proposed rule as a before and after, with a test run. Confirm is the only thing that saves. */
export function RuleReview({ draft, onConfirm, onDone }: RuleReviewProps) {
  const [busy, setBusy] = useState(false);
  const { rule, change } = draft;

  const confirm = async () => {
    setBusy(true);
    try {
      await onConfirm({
        requestType: rule.request_type.toLowerCase() as RequestType,
        condition: rule.condition,
        action: 'AUTO_APPROVE',
        gradeId: rule.grade_id,
        isActive: true,
      });
      onDone();
    } catch {
      // The save reports its own error; the draft stays so the admin can try again.
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-3 rounded-md border p-4" aria-live="polite">
      <p className="text-sm font-medium">
        {rule.request_type} rule for {draft.grade_name}
      </p>
      <p className="text-sm text-muted-foreground">{FIELD_LABEL[change.field] ?? change.field}</p>
      <p className="text-lg">
        <span className="text-muted-foreground">{change.before ?? 'no rule yet'}</span> to{' '}
        <strong>{change.after}</strong>
      </p>
      <RuleDryRun key={JSON.stringify(rule)} rule={rule} />
      <div className="flex gap-2">
        <Button onClick={() => void confirm()} disabled={busy}>
          Confirm and save
        </Button>
        <Button variant="outline" onClick={onDone} disabled={busy}>
          Discard
        </Button>
      </div>
    </div>
  );
}
