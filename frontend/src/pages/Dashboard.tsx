import type { TypedRequest } from '@/types';
import { useAuth } from '@/contexts/AuthContext';
import { useLeaves } from '@/hooks/useLeaves';
import { useExpenses } from '@/hooks/useExpenses';
import { useDiscounts } from '@/hooks/useDiscounts';
import { useBalances } from '@/hooks/useBalances';
import { AppLayout } from '@/components/layout/AppLayout';
import { StatusBadge } from '@/components/ui/status-badge';
import { Card, CardContent, CardDescription, CardHeader } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import {
  Clock,
  CalendarDays,
  Receipt,
  Percent,
  ArrowRight,
} from 'lucide-react';
import { Link } from 'react-router-dom';
import { format, differenceInDays } from 'date-fns';
import { useState, useMemo } from 'react';
import { HomeCards } from '@/components/dashboard/HomeCards';
import { BalanceUsageDialog } from '@/components/balances/BalanceUsageDialog';
import { RequestDetailDialog } from '@/components/dashboard/RequestDetailDialog';

const rupees = (n: number) => `\u20b9${n.toLocaleString('en-IN')}`;

const getRequestDetails = (request: TypedRequest) => {
  if (request.type === 'leave') {
    return `${request.leaveType} • ${format(new Date(request.fromDate), 'MMM d')} - ${format(new Date(request.toDate), 'MMM d, yyyy')}`;
  } else if (request.type === 'expense') {
    return `${request.category} • ${rupees(request.amount)}`;
  } else {
    return `${request.discountPercentage}% discount request`;
  }
};

export default function Dashboard() {
  const { user } = useAuth();
  const { myLeaves, pendingLeaves } = useLeaves();
  const { myExpenses, pendingExpenses } = useExpenses();
  const { myDiscounts, pendingDiscounts } = useDiscounts();
  const { balances: unifiedBalances } = useBalances();

  const isManager = user?.role === 'manager';
  const isAdmin = user?.role === 'admin';
  const isApprover = isManager || isAdmin;

  const [usageDialogOpen, setUsageDialogOpen] = useState(false);
  const [usageType, setUsageType] = useState<'leave' | 'expense' | 'discount'>('leave');
  const [usageTitle, setUsageTitle] = useState('');

  const [detailDialogOpen, setDetailDialogOpen] = useState(false);
  const [selectedRequest, setSelectedRequest] = useState<TypedRequest | null>(null);

  const recentRequests = useMemo(() => {
    const list = isApprover
      ? [
        ...pendingLeaves.map(r => ({ ...r, type: 'leave' as const })),
        ...pendingExpenses.map(r => ({ ...r, type: 'expense' as const })),
        ...pendingDiscounts.map(r => ({ ...r, type: 'discount' as const })),
      ]
      : [
        ...myLeaves.map(r => ({ ...r, type: 'leave' as const })),
        ...myExpenses.map(r => ({ ...r, type: 'expense' as const })),
        ...myDiscounts.map(r => ({ ...r, type: 'discount' as const })),
      ];

    return list
      .sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime())
      .slice(0, 5);
  }, [myLeaves, myExpenses, myDiscounts, pendingLeaves, pendingExpenses, pendingDiscounts, isApprover]);

  const getUsageData = (type: 'leave' | 'expense' | 'discount') => {
    if (type === 'leave') {
      return myLeaves
        .filter(r => r.status === 'approved' || r.status === 'auto_approved')
        .map(r => ({
          id: r.id,
          date: r.createdAt,
          description: `${r.leaveType} • ${format(new Date(r.fromDate), 'MMM d')} - ${format(new Date(r.toDate), 'MMM d')}`,
          amount: differenceInDays(new Date(r.toDate), new Date(r.fromDate)) + 1
        }));
    } else if (type === 'expense') {
      return myExpenses
        .filter(r => r.status === 'approved' || r.status === 'auto_approved')
        .map(r => ({
          id: r.id,
          date: r.createdAt,
          description: r.category,
          amount: r.amount
        }));
    } else {
      return myDiscounts
        .filter(r => r.status === 'approved' || r.status === 'auto_approved')
        .map(r => ({
          id: r.id,
          date: r.createdAt,
          description: 'Benefit Discount',
          amount: r.discountPercentage
        }));
    }
  };

  const balances = unifiedBalances && !isAdmin ? [
    { type: 'leave' as const, title: 'Leave', left: `${unifiedBalances.leaves[0]?.balance ?? 0} days`, apply: '/leaves' },
    { type: 'expense' as const, title: 'Expense', left: rupees(unifiedBalances.expenses.remaining), apply: '/expenses' },
    { type: 'discount' as const, title: 'Discount', left: `${unifiedBalances.discounts.remaining}%`, apply: '/discounts' },
  ] : [];

  return (
    <AppLayout>
      <div className="space-y-6">
        <div>
          <h1 className="text-3xl font-bold tracking-tight">Welcome, {user?.name}</h1>
          <p className="text-muted-foreground">{format(new Date(), 'EEEE, d MMMM')}</p>
        </div>

        <div className="grid items-start gap-6 lg:grid-cols-12">
          <div className="space-y-4 lg:col-span-5">
            {balances.length > 0 && (
              <Card>
                <CardHeader className="pb-2">
                  <h2 className="text-base font-semibold">Balances left this year</h2>
                </CardHeader>
                <CardContent className="grid grid-cols-3 gap-2">
                  {balances.map((b) => (
                    <div key={b.type} className="flex flex-col items-start gap-1">
                      <button
                        type="button"
                        className="min-h-11 text-left"
                        onClick={() => { setUsageType(b.type); setUsageTitle(b.title); setUsageDialogOpen(true); }}
                      >
                        <span className="block text-xl font-bold">{b.left}</span>
                        <span className="text-sm text-muted-foreground">{b.title}</span>
                        <span className="sr-only">, see what was used</span>
                      </button>
                      <Button variant="outline" asChild className="h-11 w-full">
                        <Link to={b.apply} aria-label={`Apply: ${b.title}`}>Apply</Link>
                      </Button>
                    </div>
                  ))}
                </CardContent>
              </Card>
            )}
            <HomeCards names={['my_pending', 'holidays']} />
          </div>

          {/* On a phone, whoever has things to act on sees them first. */}
          <div className={`space-y-4 lg:col-span-7 ${user?.role === 'employee' ? '' : 'order-first lg:order-none'}`}>
            <HomeCards names={['inbox', 'team_away', 'open_requests', 'joiners_leavers', 'headcount', 'turnaround']} />
            <Card className="border-none shadow-none bg-transparent">
              <CardHeader className="px-0 pt-0">
                <div className="flex items-center justify-between">
                  <div>
                    <h2 className="text-xl font-bold">
                      {isApprover ? 'Recent Team Activity' : 'Recent Activity'}
                    </h2>
                    <CardDescription>
                      {isApprover ? 'Lately submitted requests from your team' : 'Track your latest request statuses'}
                    </CardDescription>
                  </div>
                  <Button variant="ghost" size="sm" asChild className="h-11 text-primary hover:text-primary hover:bg-primary/10">
                    <Link to={isApprover ? "/pending-approvals" : "/my-requests"} className="flex items-center gap-1 font-bold">
                      {isApprover ? 'View All' : 'History'} <ArrowRight className="h-4 w-4" />
                    </Link>
                  </Button>
                </div>
              </CardHeader>
              <CardContent className="px-0">
                <div className="grid gap-3">
                  {recentRequests.map((request) => (
                    <button
                      key={`${request.type}-${request.id}`}
                      onClick={() => {
                        setSelectedRequest(request);
                        setDetailDialogOpen(true);
                      }}
                      className="flex items-center justify-between p-4 rounded-2xl bg-card border border-border/40 hover:border-primary/40 hover:shadow-md transition-all group text-left w-full"
                    >
                      <div className="flex items-center gap-4">
                        <div className={`p-3 rounded-xl transition-colors ${request.type === 'leave' ? 'bg-leave-bg text-leave' :
                          request.type === 'expense' ? 'bg-expense-bg text-expense' : 'bg-discount-bg text-discount'
                          }`}>
                          {request.type === 'leave' && <CalendarDays className="h-5 w-5" />}
                          {request.type === 'expense' && <Receipt className="h-5 w-5" />}
                          {request.type === 'discount' && <Percent className="h-5 w-5" />}
                        </div>
                        <div className="space-y-0.5">
                          <p className="font-bold text-sm capitalize group-hover:text-primary transition-colors">
                            {request.type} Request
                          </p>
                          <p className="text-xs text-muted-foreground flex items-center gap-1.5 font-medium">
                            {getRequestDetails(request)}
                          </p>
                        </div>
                      </div>
                      <div className="flex items-center gap-3">
                        <StatusBadge status={request.status} />
                        <ArrowRight className="h-4 w-4 opacity-0 group-hover:opacity-100 -translate-x-2 group-hover:translate-x-0 transition-all text-muted-foreground" />
                      </div>
                    </button>
                  ))}
                  {recentRequests.length === 0 && (
                    <div className="text-center py-12 rounded-2xl border-2 border-dashed border-muted">
                      <Clock className="mx-auto h-12 w-12 text-muted-foreground opacity-20 mb-3" />
                      <p className="text-muted-foreground font-medium">No activity yet</p>
                    </div>
                  )}
                </div>
              </CardContent>
            </Card>
          </div>
        </div>
      </div>

      <BalanceUsageDialog
        isOpen={usageDialogOpen}
        onClose={() => setUsageDialogOpen(false)}
        title={usageTitle}
        type={usageType}
        usage={getUsageData(usageType)}
      />

      <RequestDetailDialog
        isOpen={detailDialogOpen}
        onClose={() => setDetailDialogOpen(false)}
        request={selectedRequest}
      />
    </AppLayout>
  );
}
