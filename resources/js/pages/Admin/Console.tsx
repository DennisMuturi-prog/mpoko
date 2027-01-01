import { router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import { AppShell } from '@/layouts/AppShell';
import type {
    AdminPendingVerificationItem,
    AdminReportItem,
    AdminSuspendedUserItem,
    AdminVerificationReviewItem,
    ReportReason,
    Service,
    SharedProps,
    UserRole,
} from '@/types/mpoko';

interface Props {
    openReports: AdminReportItem[];
    recentHandledReports: AdminReportItem[];
    suspendedUsers: AdminSuspendedUserItem[];
    pendingVerifications: AdminPendingVerificationItem[];
    recentVerificationReviews: AdminVerificationReviewItem[];
    services: Service[];
}

type AdminTab = 'reports' | 'verifications' | 'services';

const reasonLabels: Record<ReportReason, string> = {
    harassment: 'Harassment',
    safety_concern: 'Safety Concern',
    fake_profile: 'Fake Profile',
    underage_concern: 'Underage Concern',
    scam_or_fraud: 'Scam or Fraud',
    other: 'Other',
};

function roleLabel(role: UserRole): string {
    return role === 'sex_worker' ? 'Sex Worker' : 'Sex Enjoyer';
}

function formatTimestamp(iso: string | null): string {
    if (!iso) {
        return '—';
    }

    const parsed = new Date(iso);
    if (Number.isNaN(parsed.getTime())) {
        return iso;
    }

    return parsed.toLocaleString(undefined, {
        dateStyle: 'medium',
        timeStyle: 'short',
    });
}

function OpenReportCard({ report, currentAdminId }: { report: AdminReportItem; currentAdminId: number }) {
    const [note, setNote] = useState('');
    const [busy, setBusy] = useState(false);

    function submitReview(status: 'resolved' | 'dismissed') {
        router.patch(
            `/admin/reports/${report.id}`,
            {
                status,
                resolution_note: note,
            },
            {
                preserveScroll: true,
                onStart: () => setBusy(true),
                onFinish: () => setBusy(false),
            },
        );
    }

    function toggleSuspension() {
        const isSuspended = report.reported_suspended_at !== null;
        if (isSuspended) {
            router.delete(`/admin/users/${report.reported_id}/suspension`, {
                preserveScroll: true,
                onStart: () => setBusy(true),
                onFinish: () => setBusy(false),
            });
            return;
        }

        router.post(
            `/admin/users/${report.reported_id}/suspension`,
            {},
            {
                preserveScroll: true,
                onStart: () => setBusy(true),
                onFinish: () => setBusy(false),
            },
        );
    }

    const isSuspended = report.reported_suspended_at !== null;

    return (
        <article className="space-y-3 rounded-2xl border border-zinc-800 bg-zinc-900/70 p-4">
            <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                        <span className="rounded-full border border-rose-500/30 bg-rose-500/10 px-2.5 py-0.5 text-xs font-medium text-rose-200">
                            {reasonLabels[report.reason]}
                        </span>
                        <span className="text-xs text-zinc-500">Report #{report.id}</span>
                        {isSuspended && (
                            <span className="rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-200">
                                Suspended
                            </span>
                        )}
                    </div>
                    <p className="text-sm text-zinc-200">
                        <span className="font-semibold text-white">{report.reporter_display_name}</span>{' '}
                        <span className="text-xs text-zinc-400">({roleLabel(report.reporter_role)})</span> reported{' '}
                        <span className="font-semibold text-white">{report.reported_display_name}</span>{' '}
                        <span className="text-xs text-zinc-400">({roleLabel(report.reported_role)})</span>
                    </p>
                </div>
                <span className="text-xs text-zinc-400">{formatTimestamp(report.created_at)}</span>
            </div>

            {(report.conversation_id !== null || report.link_up_id !== null) && (
                <div className="flex flex-wrap gap-2 text-xs text-zinc-400">
                    {report.conversation_id !== null && (
                        <span className="rounded-lg border border-zinc-800 bg-zinc-950/60 px-2.5 py-1">
                            Conversation #{report.conversation_id}
                        </span>
                    )}
                    {report.link_up_id !== null && (
                        <span className="rounded-lg border border-zinc-800 bg-zinc-950/60 px-2.5 py-1">
                            Link-Up #{report.link_up_id}
                        </span>
                    )}
                </div>
            )}

            {report.details && (
                <p className="rounded-xl border border-zinc-800/80 bg-zinc-950/60 px-3 py-2 text-sm whitespace-pre-wrap text-zinc-200">
                    {report.details}
                </p>
            )}

            <div className="space-y-2">
                <label htmlFor={`report-note-${report.id}`} className="block text-xs font-medium text-zinc-300">
                    Resolution note
                </label>
                <textarea
                    id={`report-note-${report.id}`}
                    rows={2}
                    maxLength={1000}
                    value={note}
                    onChange={(event) => setNote(event.target.value)}
                    placeholder="Record moderation decision or follow-up details..."
                    className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                />
            </div>

            <div className="flex flex-wrap items-center gap-2 pt-1">
                <button
                    type="button"
                    disabled={busy}
                    onClick={() => submitReview('resolved')}
                    className="rounded-xl bg-emerald-600 px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-emerald-500 disabled:opacity-50"
                >
                    Resolve
                </button>
                <button
                    type="button"
                    disabled={busy}
                    onClick={() => submitReview('dismissed')}
                    className="rounded-xl border border-zinc-700 bg-zinc-800 px-3.5 py-2 text-xs font-semibold text-zinc-100 transition hover:bg-zinc-700 disabled:opacity-50"
                >
                    Dismiss
                </button>

                {report.reported_id !== currentAdminId && (
                    <button
                        type="button"
                        disabled={busy}
                        onClick={toggleSuspension}
                        className={`ml-auto rounded-xl border px-3.5 py-2 text-xs font-semibold transition disabled:opacity-50 ${
                            isSuspended
                                ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200 hover:bg-emerald-500/20'
                                : 'border-rose-500/40 bg-rose-500/15 text-rose-200 hover:bg-rose-500/25'
                        }`}
                    >
                        {isSuspended ? 'Unsuspend Account' : 'Suspend Account'}
                    </button>
                )}
            </div>
        </article>
    );
}

function HandledReportCard({ report, currentAdminId }: { report: AdminReportItem; currentAdminId: number }) {
    const [busy, setBusy] = useState(false);
    const isSuspended = report.reported_suspended_at !== null;

    function toggleSuspension() {
        if (isSuspended) {
            router.delete(`/admin/users/${report.reported_id}/suspension`, {
                preserveScroll: true,
                onStart: () => setBusy(true),
                onFinish: () => setBusy(false),
            });
            return;
        }

        router.post(
            `/admin/users/${report.reported_id}/suspension`,
            {},
            {
                preserveScroll: true,
                onStart: () => setBusy(true),
                onFinish: () => setBusy(false),
            },
        );
    }

    return (
        <article className="space-y-2 rounded-2xl border border-zinc-800/80 bg-zinc-900/40 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-2">
                    <span
                        className={`rounded-full px-2.5 py-0.5 text-xs font-medium ${
                            report.status === 'resolved'
                                ? 'border border-emerald-500/30 bg-emerald-500/10 text-emerald-200'
                                : 'border border-zinc-700 bg-zinc-800 text-zinc-300'
                        }`}
                    >
                        {report.status === 'resolved' ? 'Resolved' : 'Dismissed'}
                    </span>
                    <span className="rounded-full border border-zinc-700 bg-zinc-900 px-2 py-0.5 text-xs text-zinc-300">
                        {reasonLabels[report.reason]}
                    </span>
                    {isSuspended && (
                        <span className="rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-200">
                            Suspended
                        </span>
                    )}
                </div>
                <span className="text-xs text-zinc-500">{formatTimestamp(report.reviewed_at)}</span>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="text-sm text-zinc-300">
                    <span className="font-medium text-zinc-100">{report.reporter_display_name}</span> reported{' '}
                    <span className="font-medium text-zinc-100">{report.reported_display_name}</span>
                    {report.reviewed_by_display_name && (
                        <span className="text-xs text-zinc-500"> · Reviewed by {report.reviewed_by_display_name}</span>
                    )}
                </p>

                {report.reported_id !== currentAdminId && (
                    <button
                        type="button"
                        disabled={busy}
                        onClick={toggleSuspension}
                        className={`rounded-lg border px-2.5 py-1 text-xs font-medium transition disabled:opacity-50 ${
                            isSuspended
                                ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200 hover:bg-emerald-500/20'
                                : 'border-rose-500/40 bg-rose-500/10 text-rose-200 hover:bg-rose-500/20'
                        }`}
                    >
                        {isSuspended ? 'Unsuspend' : 'Suspend'}
                    </button>
                )}
            </div>

            {report.resolution_note && <p className="text-xs text-zinc-400">Note: {report.resolution_note}</p>}
        </article>
    );
}

function PendingVerificationCard({ item }: { item: AdminPendingVerificationItem }) {
    const [note, setNote] = useState('');
    const [localError, setLocalError] = useState<string | null>(null);
    const [busy, setBusy] = useState(false);

    function submitDecision(decision: 'verified' | 'rejected') {
        const trimmed = note.trim();
        if (trimmed.length === 0) {
            setLocalError('Please enter an audit note before recording a Verification override.');
            return;
        }

        setLocalError(null);
        router.post(
            `/admin/verifications/${item.profile_id}/review`,
            {
                decision,
                note: trimmed,
            },
            {
                preserveScroll: true,
                onStart: () => setBusy(true),
                onError: (errors) => setLocalError(errors.note ?? errors.decision ?? null),
                onFinish: () => setBusy(false),
            },
        );
    }

    return (
        <article className="space-y-3 rounded-2xl border border-zinc-800 bg-zinc-900/70 p-4">
            <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                    <div className="flex items-center gap-2">
                        <h3 className="text-sm font-semibold text-white">{item.display_name}</h3>
                        <span className="rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-200">
                            Needs Review
                        </span>
                    </div>
                    <p className="mt-0.5 text-xs text-zinc-400">
                        Age: {item.age > 0 ? item.age : 'Unknown'} · Profile #{item.profile_id}
                    </p>
                </div>
                <span className="text-xs text-zinc-400">{formatTimestamp(item.updated_at)}</span>
            </div>

            <div className="rounded-xl border border-zinc-800/80 bg-zinc-950/60 px-3 py-2 text-xs text-zinc-300">
                <span className="text-zinc-500">Provider reference:</span>{' '}
                <code className="font-mono text-zinc-100">{item.verification_provider_ref ?? 'None recorded'}</code>
            </div>

            <div className="space-y-1.5">
                <label
                    htmlFor={`verification-note-${item.profile_id}`}
                    className="block text-xs font-medium text-zinc-300"
                >
                    Audit note (required)
                </label>
                <textarea
                    id={`verification-note-${item.profile_id}`}
                    rows={2}
                    maxLength={500}
                    value={note}
                    onChange={(event) => {
                        setNote(event.target.value);
                        if (localError) {
                            setLocalError(null);
                        }
                    }}
                    placeholder="Document why this Sex Worker Verification is being approved or rejected..."
                    className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                />
                {localError && <p className="text-xs text-rose-400">{localError}</p>}
            </div>

            <div className="flex flex-wrap gap-2">
                <button
                    type="button"
                    disabled={busy}
                    onClick={() => submitDecision('verified')}
                    className="rounded-xl bg-emerald-600 px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-emerald-500 disabled:opacity-50"
                >
                    Approve (Verified)
                </button>
                <button
                    type="button"
                    disabled={busy}
                    onClick={() => submitDecision('rejected')}
                    className="rounded-xl border border-rose-500/40 bg-rose-500/15 px-3.5 py-2 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/25 disabled:opacity-50"
                >
                    Reject
                </button>
            </div>
        </article>
    );
}

function SuspendedAccountRow({ account }: { account: AdminSuspendedUserItem }) {
    const [busy, setBusy] = useState(false);

    function handleUnsuspend() {
        router.delete(`/admin/users/${account.id}/suspension`, {
            preserveScroll: true,
            onStart: () => setBusy(true),
            onFinish: () => setBusy(false),
        });
    }

    return (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-zinc-800 bg-zinc-900/70 p-4">
            <div className="space-y-0.5">
                <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-semibold text-white">{account.display_name}</span>
                    <span className="rounded-full border border-zinc-700 bg-zinc-800 px-2 py-0.5 text-[11px] text-zinc-300">
                        {roleLabel(account.role)}
                    </span>
                    <span className="rounded-full border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-[11px] font-medium text-amber-200">
                        Suspended
                    </span>
                </div>
                <p className="text-xs text-zinc-400">
                    User #{account.id} · Suspended {formatTimestamp(account.suspended_at)}
                </p>
            </div>
            <button
                type="button"
                disabled={busy}
                onClick={handleUnsuspend}
                className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-3.5 py-2 text-xs font-semibold text-emerald-200 transition hover:bg-emerald-500/20 disabled:opacity-50"
            >
                {busy ? 'Unsuspending...' : 'Unsuspend'}
            </button>
        </div>
    );
}

function ServiceCatalogRow({ service }: { service: Service }) {
    const [name, setName] = useState(service.name);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string | null>(null);

    function handleRename(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        setError(null);
        router.patch(
            `/admin/services/${service.id}`,
            {
                name,
                active: service.active,
            },
            {
                preserveScroll: true,
                onStart: () => setBusy(true),
                onError: (errors) => setError(errors.name ?? errors.active ?? 'Could not update Service.'),
                onSuccess: () => setError(null),
                onFinish: () => setBusy(false),
            },
        );
    }

    function toggleActive() {
        setError(null);
        router.patch(
            `/admin/services/${service.id}`,
            {
                name: service.name,
                active: !service.active,
            },
            {
                preserveScroll: true,
                onStart: () => setBusy(true),
                onError: (errors) => setError(errors.name ?? errors.active ?? 'Could not update Service.'),
                onSuccess: () => setError(null),
                onFinish: () => setBusy(false),
            },
        );
    }

    return (
        <div className="space-y-2 rounded-2xl border border-zinc-800 bg-zinc-900/70 p-4">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
                <form onSubmit={handleRename} className="flex flex-1 flex-wrap items-center gap-2">
                    <input
                        type="text"
                        value={name}
                        maxLength={80}
                        onChange={(event) => {
                            setName(event.target.value);
                            if (error) {
                                setError(null);
                            }
                        }}
                        aria-label={`Service name for ${service.name}`}
                        className="min-w-44 flex-1 rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-white focus:border-rose-500 focus:outline-none"
                    />
                    <button
                        type="submit"
                        disabled={busy}
                        className="rounded-xl border border-zinc-700 bg-zinc-800 px-3 py-2 text-xs font-semibold text-zinc-100 transition hover:bg-zinc-700 disabled:opacity-50"
                    >
                        Save Name
                    </button>
                </form>

                <div className="flex items-center justify-between gap-3 sm:justify-end">
                    <div className="flex items-center gap-2">
                        <span className="font-mono text-xs text-zinc-500">{service.slug}</span>
                        <span
                            className={`rounded-full px-2.5 py-0.5 text-[11px] font-medium ${
                                service.active
                                    ? 'border border-emerald-500/30 bg-emerald-500/10 text-emerald-200'
                                    : 'border border-zinc-700 bg-zinc-800 text-zinc-400'
                            }`}
                        >
                            {service.active ? 'Active' : 'Inactive'}
                        </span>
                    </div>
                    <button
                        type="button"
                        disabled={busy}
                        onClick={toggleActive}
                        className={`rounded-xl border px-3 py-2 text-xs font-semibold transition disabled:opacity-50 ${
                            service.active
                                ? 'border-amber-500/40 bg-amber-500/10 text-amber-200 hover:bg-amber-500/20'
                                : 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200 hover:bg-emerald-500/20'
                        }`}
                    >
                        {service.active ? 'Deactivate' : 'Activate'}
                    </button>
                </div>
            </div>
            {error && (
                <p role="alert" className="text-xs text-rose-400">
                    {error}
                </p>
            )}
        </div>
    );
}

export default function Console({
    openReports,
    recentHandledReports,
    suspendedUsers,
    pendingVerifications,
    recentVerificationReviews,
    services,
}: Props) {
    const page = usePage<SharedProps>();
    const currentAdminId = page.props.auth.user?.id ?? 0;
    const [activeTab, setActiveTab] = useState<AdminTab>('reports');

    const createServiceForm = useForm({
        name: '',
    });

    function handleCreateService(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        createServiceForm.post('/admin/services', {
            preserveScroll: true,
            onSuccess: () => createServiceForm.reset('name'),
        });
    }

    return (
        <AppShell title="Admin Moderation Console" wide>
            <section className="space-y-4">
                <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-4">
                    <h1 className="text-lg font-semibold text-white">Moderation Console</h1>
                    <p className="mt-1 text-xs text-zinc-400">
                        Review safety Reports, record manual Sex Worker Verification overrides, and manage the platform
                        Service catalog.
                    </p>

                    <div role="tablist" aria-label="Admin moderation sections" className="mt-4 grid grid-cols-3 gap-2">
                        <button
                            type="button"
                            role="tab"
                            aria-selected={activeTab === 'reports'}
                            onClick={() => setActiveTab('reports')}
                            className={`rounded-xl border px-3 py-2 text-xs font-semibold transition ${
                                activeTab === 'reports'
                                    ? 'border-rose-500/40 bg-rose-500/15 text-rose-200'
                                    : 'border-zinc-800 bg-zinc-950/60 text-zinc-400 hover:text-zinc-100'
                            }`}
                        >
                            Reports ({openReports.length})
                        </button>
                        <button
                            type="button"
                            role="tab"
                            aria-selected={activeTab === 'verifications'}
                            onClick={() => setActiveTab('verifications')}
                            className={`rounded-xl border px-3 py-2 text-xs font-semibold transition ${
                                activeTab === 'verifications'
                                    ? 'border-rose-500/40 bg-rose-500/15 text-rose-200'
                                    : 'border-zinc-800 bg-zinc-950/60 text-zinc-400 hover:text-zinc-100'
                            }`}
                        >
                            Verification ({pendingVerifications.length})
                        </button>
                        <button
                            type="button"
                            role="tab"
                            aria-selected={activeTab === 'services'}
                            onClick={() => setActiveTab('services')}
                            className={`rounded-xl border px-3 py-2 text-xs font-semibold transition ${
                                activeTab === 'services'
                                    ? 'border-rose-500/40 bg-rose-500/15 text-rose-200'
                                    : 'border-zinc-800 bg-zinc-950/60 text-zinc-400 hover:text-zinc-100'
                            }`}
                        >
                            Service Catalog ({services.length})
                        </button>
                    </div>
                </div>

                {activeTab === 'reports' && (
                    <div className="space-y-6">
                        <div className="space-y-3">
                            <h2 className="text-sm font-semibold text-white">Open Reports Queue</h2>
                            {openReports.length === 0 ? (
                                <p className="rounded-2xl border border-zinc-800 bg-zinc-900/40 p-6 text-center text-sm text-zinc-400">
                                    No open Reports awaiting moderation.
                                </p>
                            ) : (
                                <div className="space-y-3">
                                    {openReports.map((report) => (
                                        <OpenReportCard
                                            key={report.id}
                                            report={report}
                                            currentAdminId={currentAdminId}
                                        />
                                    ))}
                                </div>
                            )}
                        </div>

                        <div className="space-y-3">
                            <h2 className="text-sm font-semibold text-white">Recently Handled Reports</h2>
                            {recentHandledReports.length === 0 ? (
                                <p className="rounded-2xl border border-zinc-800/80 bg-zinc-900/30 p-4 text-center text-xs text-zinc-500">
                                    No Reports have been resolved or dismissed yet.
                                </p>
                            ) : (
                                <div className="space-y-2.5">
                                    {recentHandledReports.map((report) => (
                                        <HandledReportCard
                                            key={report.id}
                                            report={report}
                                            currentAdminId={currentAdminId}
                                        />
                                    ))}
                                </div>
                            )}
                        </div>

                        <div className="space-y-3">
                            <h2 className="text-sm font-semibold text-white">
                                Suspended Accounts ({suspendedUsers.length})
                            </h2>
                            {suspendedUsers.length === 0 ? (
                                <p className="rounded-2xl border border-zinc-800/80 bg-zinc-900/30 p-4 text-center text-xs text-zinc-500">
                                    No accounts are currently suspended.
                                </p>
                            ) : (
                                <div className="space-y-2.5">
                                    {suspendedUsers.map((account) => (
                                        <SuspendedAccountRow key={account.id} account={account} />
                                    ))}
                                </div>
                            )}
                        </div>
                    </div>
                )}

                {activeTab === 'verifications' && (
                    <div className="space-y-6">
                        <div className="space-y-3">
                            <h2 className="text-sm font-semibold text-white">Needs Review Queue</h2>
                            {pendingVerifications.length === 0 ? (
                                <p className="rounded-2xl border border-zinc-800 bg-zinc-900/40 p-6 text-center text-sm text-zinc-400">
                                    No Sex Worker profiles currently need manual Verification review.
                                </p>
                            ) : (
                                <div className="space-y-3">
                                    {pendingVerifications.map((item) => (
                                        <PendingVerificationCard key={item.profile_id} item={item} />
                                    ))}
                                </div>
                            )}
                        </div>

                        <div className="space-y-3">
                            <h2 className="text-sm font-semibold text-white">Verification Audit Trail</h2>
                            {recentVerificationReviews.length === 0 ? (
                                <p className="rounded-2xl border border-zinc-800/80 bg-zinc-900/30 p-4 text-center text-xs text-zinc-500">
                                    No manual Verification reviews recorded yet.
                                </p>
                            ) : (
                                <div className="overflow-x-auto rounded-2xl border border-zinc-800 bg-zinc-900/40">
                                    <table className="w-full text-left text-xs">
                                        <thead className="border-b border-zinc-800 text-zinc-400">
                                            <tr>
                                                <th className="px-4 py-3 font-medium">Sex Worker</th>
                                                <th className="px-4 py-3 font-medium">Reviewer</th>
                                                <th className="px-4 py-3 font-medium">Decision</th>
                                                <th className="px-4 py-3 font-medium">Audit Note</th>
                                                <th className="px-4 py-3 font-medium">Recorded</th>
                                            </tr>
                                        </thead>
                                        <tbody className="divide-y divide-zinc-800/70">
                                            {recentVerificationReviews.map((review) => (
                                                <tr key={review.id} className="text-zinc-200">
                                                    <td className="px-4 py-3 font-medium text-white">
                                                        {review.worker_display_name}
                                                    </td>
                                                    <td className="px-4 py-3 text-zinc-300">
                                                        {review.reviewer_display_name}
                                                    </td>
                                                    <td className="px-4 py-3">
                                                        <span
                                                            className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                                                                review.decision === 'verified'
                                                                    ? 'border border-emerald-500/30 bg-emerald-500/10 text-emerald-200'
                                                                    : 'border border-rose-500/30 bg-rose-500/10 text-rose-200'
                                                            }`}
                                                        >
                                                            {review.decision === 'verified' ? 'Verified' : 'Rejected'}
                                                        </span>
                                                    </td>
                                                    <td className="max-w-xs px-4 py-3 text-zinc-300">{review.note}</td>
                                                    <td className="whitespace-nowrap px-4 py-3 text-zinc-400">
                                                        {formatTimestamp(review.created_at)}
                                                    </td>
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </div>
                            )}
                        </div>
                    </div>
                )}

                {activeTab === 'services' && (
                    <div className="space-y-4">
                        <form
                            onSubmit={handleCreateService}
                            className="space-y-3 rounded-2xl border border-zinc-800 bg-zinc-900/70 p-4"
                        >
                            <div>
                                <h2 className="text-sm font-semibold text-white">Add Service to Catalog</h2>
                                <p className="mt-0.5 text-xs text-zinc-400">
                                    New Services become available for Sex Workers to pair with Rates and for Sex
                                    Enjoyers to filter Scans.
                                </p>
                            </div>
                            <div className="flex flex-col gap-2 sm:flex-row">
                                <input
                                    type="text"
                                    value={createServiceForm.data.name}
                                    maxLength={80}
                                    onChange={(event) => createServiceForm.setData('name', event.target.value)}
                                    placeholder="e.g. Dinner Date"
                                    className="flex-1 rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                />
                                <button
                                    type="submit"
                                    disabled={createServiceForm.processing}
                                    className="rounded-xl bg-rose-600 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-500 disabled:opacity-50"
                                >
                                    {createServiceForm.processing ? 'Adding...' : 'Add Service'}
                                </button>
                            </div>
                            {createServiceForm.errors.name && (
                                <p className="text-xs text-rose-400">{createServiceForm.errors.name}</p>
                            )}
                        </form>

                        <div className="space-y-2.5">
                            {services.map((service) => (
                                <ServiceCatalogRow
                                    key={`${service.id}-${service.name}-${String(service.active)}`}
                                    service={service}
                                />
                            ))}
                        </div>
                    </div>
                )}
            </section>
        </AppShell>
    );
}
