import { useForm } from '@inertiajs/react';
import { type FormEvent, useState } from 'react';

import type { ReportReason } from '@/types/mpoko';

export interface SafetyActionsProps {
    targetUserId: number;
    targetDisplayName: string;
    conversationId?: number | null;
    linkUpId?: number | null;
    compact?: boolean;
    hideBlock?: boolean;
}

const REPORT_REASONS: Array<{ value: ReportReason; label: string }> = [
    { value: 'harassment', label: 'Harassment' },
    { value: 'safety_concern', label: 'Safety concern' },
    { value: 'fake_profile', label: 'Fake profile' },
    { value: 'underage_concern', label: 'Underage concern' },
    { value: 'scam_or_fraud', label: 'Scam or fraud' },
    { value: 'other', label: 'Other' },
];

export function SafetyActions({
    targetUserId,
    targetDisplayName,
    conversationId = null,
    linkUpId = null,
    compact = false,
    hideBlock = false,
}: SafetyActionsProps) {
    const [confirmingBlock, setConfirmingBlock] = useState(false);
    const [reporting, setReporting] = useState(false);

    const blockForm = useForm<{ blocked_user_id: number }>({
        blocked_user_id: targetUserId,
    });

    const reportForm = useForm<{
        reported_user_id: number;
        reason: ReportReason;
        details: string;
        conversation_id: number | null;
        link_up_id: number | null;
        also_block: boolean;
    }>({
        reported_user_id: targetUserId,
        reason: 'safety_concern',
        details: '',
        conversation_id: conversationId,
        link_up_id: linkUpId,
        also_block: false,
    });

    const handleConfirmBlock = () => {
        blockForm.transform(() => ({
            blocked_user_id: targetUserId,
        }));
        blockForm.post('/blocks', {
            preserveScroll: false,
            onSuccess: () => {
                setConfirmingBlock(false);
            },
        });
    };

    const handleSubmitReport = (event: FormEvent) => {
        event.preventDefault();
        reportForm.transform((data) => ({
            reported_user_id: targetUserId,
            reason: data.reason,
            details: data.details,
            conversation_id: conversationId,
            link_up_id: linkUpId,
            also_block: data.also_block,
        }));
        reportForm.post('/reports', {
            preserveScroll: !reportForm.data.also_block,
            onSuccess: () => {
                setReporting(false);
                reportForm.reset('details', 'also_block');
            },
        });
    };

    const buttonSize = compact ? 'px-2.5 py-1 text-[11px]' : 'px-3 py-1.5 text-xs';

    return (
        <>
            <div className="flex flex-wrap items-center gap-2">
                {!hideBlock && (
                    <button
                        type="button"
                        onClick={() => setConfirmingBlock(true)}
                        className={`rounded-lg border border-rose-500/40 bg-rose-500/10 font-semibold text-rose-200 transition hover:bg-rose-500/20 ${buttonSize}`}
                    >
                        Block
                    </button>
                )}
                <button
                    type="button"
                    onClick={() => setReporting(true)}
                    className={`rounded-lg border border-zinc-700 bg-zinc-950 font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white ${buttonSize}`}
                >
                    Report
                </button>
            </div>

            {confirmingBlock && (
                <div
                    role="dialog"
                    aria-modal="true"
                    aria-labelledby={`block-dialog-title-${targetUserId}`}
                    className="fixed inset-0 z-50 flex items-end justify-center bg-zinc-950/80 p-4 backdrop-blur-sm sm:items-center"
                >
                    <div className="w-full max-w-md space-y-4 rounded-2xl border border-rose-500/30 bg-zinc-900 p-5 shadow-2xl">
                        <div className="space-y-1.5">
                            <h2
                                id={`block-dialog-title-${targetUserId}`}
                                className="text-base font-semibold text-white"
                            >
                                Block {targetDisplayName}?
                            </h2>
                            <p className="text-xs leading-5 text-zinc-300">
                                Blocking immediately closes any active Conversation, cancels any active Link-Up, stops
                                live location sharing, and permanently hides you and {targetDisplayName} from each other
                                across Mpoko.
                            </p>
                        </div>

                        {blockForm.errors.blocked_user_id && (
                            <p role="alert" className="text-xs text-rose-300">
                                {blockForm.errors.blocked_user_id}
                            </p>
                        )}

                        <div className="flex items-center justify-end gap-2">
                            <button
                                type="button"
                                disabled={blockForm.processing}
                                onClick={() => setConfirmingBlock(false)}
                                className="rounded-xl border border-zinc-700 bg-zinc-950 px-4 py-2 text-xs font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-50"
                            >
                                Cancel
                            </button>
                            <button
                                type="button"
                                disabled={blockForm.processing}
                                onClick={handleConfirmBlock}
                                className="rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-50"
                            >
                                {blockForm.processing ? 'Blocking...' : 'Confirm Block'}
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {reporting && (
                <div
                    role="dialog"
                    aria-modal="true"
                    aria-labelledby={`report-dialog-title-${targetUserId}`}
                    className="fixed inset-0 z-50 flex items-end justify-center bg-zinc-950/80 p-4 backdrop-blur-sm sm:items-center"
                >
                    <form
                        onSubmit={handleSubmitReport}
                        className="w-full max-w-md space-y-4 rounded-2xl border border-zinc-800 bg-zinc-900 p-5 shadow-2xl"
                    >
                        <div className="space-y-1">
                            <h2
                                id={`report-dialog-title-${targetUserId}`}
                                className="text-base font-semibold text-white"
                            >
                                Report {targetDisplayName}
                            </h2>
                            <p className="text-xs leading-5 text-zinc-400">
                                Your Report is queued privately for safety review.
                            </p>
                        </div>

                        {(reportForm.errors.reported_user_id || reportForm.errors.conversation_id) && (
                            <p
                                role="alert"
                                className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-200"
                            >
                                {reportForm.errors.reported_user_id ?? reportForm.errors.conversation_id}
                            </p>
                        )}

                        <div className="space-y-1.5">
                            <label
                                htmlFor={`report-reason-${targetUserId}`}
                                className="block text-xs font-medium text-zinc-300"
                            >
                                Reason
                            </label>
                            <select
                                id={`report-reason-${targetUserId}`}
                                value={reportForm.data.reason}
                                onChange={(e) => reportForm.setData('reason', e.target.value as ReportReason)}
                                className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2.5 text-sm text-zinc-100 focus:border-rose-500 focus:outline-none"
                                required
                            >
                                {REPORT_REASONS.map((item) => (
                                    <option key={item.value} value={item.value}>
                                        {item.label}
                                    </option>
                                ))}
                            </select>
                            {reportForm.errors.reason && (
                                <p className="text-xs text-rose-300">{reportForm.errors.reason}</p>
                            )}
                        </div>

                        <div className="space-y-1.5">
                            <div className="flex items-center justify-between">
                                <label
                                    htmlFor={`report-details-${targetUserId}`}
                                    className="block text-xs font-medium text-zinc-300"
                                >
                                    Details (optional)
                                </label>
                                <span className="text-[11px] text-zinc-500">{reportForm.data.details.length}/2000</span>
                            </div>
                            <textarea
                                id={`report-details-${targetUserId}`}
                                rows={3}
                                maxLength={2000}
                                value={reportForm.data.details}
                                onChange={(e) => reportForm.setData('details', e.target.value)}
                                placeholder="Share what happened so our moderation team can review..."
                                className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2.5 text-sm text-zinc-100 placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                            />
                            {reportForm.errors.details && (
                                <p className="text-xs text-rose-300">{reportForm.errors.details}</p>
                            )}
                        </div>

                        {!hideBlock && (
                            <label className="flex cursor-pointer items-start gap-2.5 rounded-xl border border-rose-500/20 bg-rose-500/5 p-3">
                                <input
                                    type="checkbox"
                                    checked={reportForm.data.also_block}
                                    onChange={(e) => reportForm.setData('also_block', e.target.checked)}
                                    className="mt-0.5 h-4 w-4 rounded border-zinc-700 bg-zinc-950 text-rose-500 focus:ring-rose-500"
                                />
                                <span className="text-xs leading-5 text-zinc-200">
                                    <span className="font-semibold text-rose-200">
                                        Also Block this user immediately
                                    </span>
                                    <span className="block text-[11px] text-zinc-400">
                                        Closes active Conversations, cancels active Link-Ups, and stops live location
                                        sharing right away.
                                    </span>
                                </span>
                            </label>
                        )}

                        <div className="flex items-center justify-end gap-2 pt-1">
                            <button
                                type="button"
                                disabled={reportForm.processing}
                                onClick={() => setReporting(false)}
                                className="rounded-xl border border-zinc-700 bg-zinc-950 px-4 py-2 text-xs font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-50"
                            >
                                Cancel
                            </button>
                            <button
                                type="submit"
                                disabled={reportForm.processing}
                                className="rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-50"
                            >
                                {reportForm.processing ? 'Submitting...' : 'Submit Report'}
                            </button>
                        </div>
                    </form>
                </div>
            )}
        </>
    );
}
