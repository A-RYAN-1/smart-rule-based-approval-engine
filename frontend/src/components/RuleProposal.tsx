import { useSearchParams } from 'react-router-dom';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { ConfirmedRule, RuleReview } from '@/components/RuleReview';
import { proposalFromLink } from '@/lib/ruleProposal';
import { ApprovalRule } from '@/types';

interface RuleProposalProps {
  rules: ApprovalRule[];
  onConfirm: (rule: ConfirmedRule) => Promise<void>;
}

/** A rule change that arrived in the page's address, for example from an AI assistant. */
export function RuleProposal({ rules, onConfirm }: RuleProposalProps) {
  const [params, setParams] = useSearchParams();
  if (!params.has('type') && !params.has('limit')) return null;
  const draft = proposalFromLink(params, rules);
  const close = () => setParams({}, { replace: true });

  return (
    <Card className="border-primary">
      <CardHeader>
        <CardTitle>Review a proposed change</CardTitle>
        <CardDescription>
          {draft
            ? 'This change came from a link, for example from an AI assistant. Nothing is saved until you confirm.'
            : 'The link does not describe a change to one of your rules, so there is nothing to review.'}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {draft ? (
          <RuleReview draft={draft} onConfirm={onConfirm} onDone={close} />
        ) : (
          <Button variant="outline" onClick={close}>
            Close
          </Button>
        )}
      </CardContent>
    </Card>
  );
}
