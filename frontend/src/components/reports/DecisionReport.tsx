import { useState } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { Clock, Download, FileText, Zap } from 'lucide-react';
import api, { apiErrorMessage, unwrap } from '@/lib/api';
import { amountText, dayString, DecisionReportData, ruleText, statusWord, TYPE_WORD, waitText } from '@/lib/decisionReport';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Skeleton } from '@/components/ui/skeleton';
import { StatCard } from '@/components/ui/stat-card';
import { TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table';
import { toast } from 'sonner';

const PATH = '/admin/reports/decisions';
const SHOWN = 25;

const daysAgo = (n: number) => dayString(new Date(Date.now() - n * 86_400_000));

const shortDate = (iso: string) => new Date(iso).toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' });
const decider = (by: string) => (by === 'rule' ? 'Rule' : by === 'system' ? 'Timed out' : by || 'Not yet');

export function DecisionReport() {
    const [from, setFrom] = useState(() => daysAgo(29));
    const [to, setTo] = useState(() => daysAgo(0));
    const [all, setAll] = useState(false);
    const [saving, setSaving] = useState(false);

    const { data, error, isPending, isPlaceholderData, refetch } = useQuery({
        queryKey: ['decision-report', from, to],
        queryFn: async () => unwrap<DecisionReportData>((await api.get(PATH, { params: { from, to } })).data),
        enabled: !!from && !!to,
        placeholderData: keepPreviousData,
    });

    async function download() {
        setSaving(true);
        try {
            const res = await api.get(PATH, { params: { from, to, format: 'csv' }, responseType: 'blob' });
            const link = document.createElement('a');
            link.href = URL.createObjectURL(res.data as Blob);
            link.download = `decisions_${from}_to_${to}.csv`;
            link.click();
            URL.revokeObjectURL(link.href);
        } catch {
            toast.error('The export did not download, try again');
        }
        setSaving(false);
    }

    const s = data?.summary;
    const rows = data ? (all ? data.rows : data.rows.slice(0, SHOWN)) : [];
    const most = data?.top_rules[0]?.requests ?? 0;

    return (
        <section aria-labelledby="decisions-title" className="space-y-4">
            <div className="flex flex-wrap items-end justify-between gap-3">
                <div>
                    <h2 id="decisions-title" className="text-xl font-semibold">Decisions</h2>
                    <p className="text-sm text-muted-foreground">What the rules decided, and how long the rest waited</p>
                </div>
                <div className="flex flex-wrap items-end gap-2">
                    <label className="text-sm text-muted-foreground">From<Input type="date" value={from} max={to} onChange={(e) => setFrom(e.target.value)} /></label>
                    <label className="text-sm text-muted-foreground">To<Input type="date" value={to} min={from} onChange={(e) => setTo(e.target.value)} /></label>
                    {[7, 30, 90].map((n) => (
                        <Button key={n} variant="outline" onClick={() => { setFrom(daysAgo(n - 1)); setTo(daysAgo(0)); }}>{n} days</Button>
                    ))}
                    <Button onClick={download} disabled={saving || !data?.rows.length || isPlaceholderData}>
                        <Download className="mr-2 h-4 w-4" />Export CSV
                    </Button>
                </div>
            </div>

            {error ? (
                <Card>
                    <CardContent role="alert" className="flex flex-wrap items-center justify-between gap-3 py-6">
                        <span>{apiErrorMessage(error, 'The report did not load')}</span>
                        <Button variant="outline" onClick={() => refetch()}>Try again</Button>
                    </CardContent>
                </Card>
            ) : isPending || !s ? (
                <div role="status" aria-label="Loading the report" className="grid gap-4 md:grid-cols-3">
                    {[0, 1, 2].map((i) => <Skeleton key={i} className="h-32 rounded-xl" />)}
                </div>
            ) : (
                <div className={isPlaceholderData ? 'space-y-4 opacity-60' : 'space-y-4'}>
                    <div className="grid gap-4 md:grid-cols-3">
                        <StatCard title="Approved by rules" value={`${s.auto_rate_percent}%`} subtitle={`${s.auto_approved} of ${s.requests} requests`} icon={Zap} variant="success" />
                        <StatCard title="Median wait for the rest" value={s.median_hours === null ? 'None yet' : waitText(s.median_hours)} subtitle={`${s.timed} decided later${s.untimed ? `, ${s.untimed} more with no recorded time` : ''}`} icon={Clock} variant="warning" />
                        <StatCard title="Went to a person" value={s.by_person + s.pending} subtitle={`${s.pending} waiting, ${s.auto_rejected} timed out`} icon={FileText} variant="primary" />
                    </div>

                    {data.rows.length === 0 ? (
                        <Card><CardContent className="py-10 text-center text-muted-foreground">No requests were submitted in these dates.</CardContent></Card>
                    ) : (
                        <>
                            <Card>
                                <CardHeader>
                                    <CardTitle>Busiest rules</CardTitle>
                                    <CardDescription>Requests each rule handled, and how many it approved by itself</CardDescription>
                                </CardHeader>
                                <CardContent>
                                    <ul className="space-y-3">
                                        {data.top_rules.map((rule) => (
                                            <li key={`${rule.type}-${rule.rule_id}`}>
                                                <div className="flex flex-wrap justify-between gap-2 text-sm">
                                                    <span className="font-medium">{ruleText(rule)}</span>
                                                    <span className="text-muted-foreground">{rule.requests} {rule.requests === 1 ? 'request' : 'requests'}, {rule.auto_approved} automatic</span>
                                                </div>
                                                <div aria-hidden="true" className="mt-1 h-2 rounded-full bg-muted">
                                                    <div className="h-2 rounded-full bg-primary" style={{ width: `${(rule.requests / most) * 100}%` }} />
                                                </div>
                                            </li>
                                        ))}
                                    </ul>
                                </CardContent>
                            </Card>

                            <Card>
                                <CardHeader>
                                    <CardTitle>Every request</CardTitle>
                                    <CardDescription>{data.rows.length} rows, newest first. The export holds the same rows.</CardDescription>
                                </CardHeader>
                                <CardContent>
                                    <ul className="divide-y md:hidden">
                                        {rows.map((r) => (
                                            <li key={`${r.type}-${r.id}`} className="py-3 text-sm">
                                                <div className="flex justify-between gap-2 font-medium">
                                                    <span>{TYPE_WORD[r.type]}, {amountText(r.type, r.value)}</span>
                                                    <span>{statusWord(r.status)}</span>
                                                </div>
                                                <div className="flex justify-between gap-2 text-muted-foreground">
                                                    <span>{r.employee}, {shortDate(r.submitted_at)}</span>
                                                    <span>{decider(r.decided_by)}</span>
                                                </div>
                                            </li>
                                        ))}
                                    </ul>
                                    <div className="hidden md:block overflow-x-auto" tabIndex={0} role="region" aria-label="Requests in the report">
                                        <table className="w-full caption-bottom text-sm">
                                            <TableHeader>
                                                <TableRow>
                                                    {['Submitted', 'Employee', 'Request', 'Status', 'Decided by'].map((h) => <TableHead key={h}>{h}</TableHead>)}
                                                </TableRow>
                                            </TableHeader>
                                            <TableBody>
                                                {rows.map((r) => (
                                                    <TableRow key={`${r.type}-${r.id}`}>
                                                        <TableCell className="whitespace-nowrap">{shortDate(r.submitted_at)}</TableCell>
                                                        <TableCell>{r.employee}</TableCell>
                                                        <TableCell className="whitespace-nowrap">{TYPE_WORD[r.type]}, {amountText(r.type, r.value)}</TableCell>
                                                        <TableCell className="whitespace-nowrap">{statusWord(r.status)}</TableCell>
                                                        <TableCell>{decider(r.decided_by)}</TableCell>
                                                    </TableRow>
                                                ))}
                                            </TableBody>
                                        </table>
                                    </div>
                                    {data.rows.length > SHOWN && (
                                        <Button variant="ghost" className="mt-2" onClick={() => setAll(!all)}>{all ? 'Show fewer' : `Show all ${data.rows.length}`}</Button>
                                    )}
                                </CardContent>
                            </Card>
                        </>
                    )}
                </div>
            )}
        </section>
    );
}
