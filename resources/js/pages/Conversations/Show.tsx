import { Link, router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useEffect, useRef, useState } from 'react';

import { AppShell } from '@/layouts/AppShell';
import { getEcho } from '@/lib/echo';
import type {
    ConversationClosedPayload,
    ConversationDetail,
    ConversationStatus,
    LinkUpItem,
    LinkUpServiceOption,
    LinkUpStatus,
    LinkUpUpdatedPayload,
    MessageItem,
    MessageSentPayload,
    SharedProps,
} from '@/types/mpoko';

interface Props {
    conversation: ConversationDetail;
    messages: MessageItem[];
    activeOrLatestLinkUp: LinkUpItem | null;
    linkUps: LinkUpItem[];
    services: LinkUpServiceOption[];
    hasActiveLinkUp: boolean;
    graceClosesAt: string | null;
}

const statusBadge: Record<ConversationStatus, { label: string; className: string }> = {
    open: {
        label: 'Open',
        className: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200',
    },
    closed: {
        label: 'Closed',
        className: 'border-zinc-700 bg-zinc-800/80 text-zinc-300',
    },
    blocked: {
        label: 'Blocked',
        className: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
    },
};

const linkUpStatusBadge: Record<LinkUpStatus, { label: string; className: string }> = {
    proposed: {
        label: 'Proposed',
        className: 'border-amber-500/30 bg-amber-500/10 text-amber-200',
    },
    confirmed: {
        label: 'Confirmed',
        className: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200',
    },
    en_route: {
        label: 'En Route',
        className: 'border-sky-500/30 bg-sky-500/10 text-sky-200',
    },
    arrived: {
        label: 'Arrived',
        className: 'border-indigo-500/30 bg-indigo-500/10 text-indigo-200',
    },
    completed: {
        label: 'Completed',
        className: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200',
    },
    declined: {
        label: 'Declined',
        className: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
    },
    withdrawn: {
        label: 'Withdrawn',
        className: 'border-zinc-700 bg-zinc-800/80 text-zinc-300',
    },
    cancelled: {
        label: 'Cancelled',
        className: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
    },
};

function isActiveStatus(status: LinkUpStatus | undefined): boolean {
    return status === 'confirmed' || status === 'en_route' || status === 'arrived';
}

function formatTime(iso: string): string {
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) {
        return '';
    }

    return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

function formatDateTime(iso: string | null): string | null {
    if (!iso) {
        return null;
    }

    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) {
        return null;
    }

    return date.toLocaleString('en-KE', {
        month: 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
    });
}

function resolveInitialService(
    services: LinkUpServiceOption[],
    pokeServiceId: number | null,
    linkUp: LinkUpItem | null,
): { serviceId: string; rate: string } {
    if (linkUp) {
        return {
            serviceId: String(linkUp.service_id),
            rate: String(linkUp.agreed_rate_kes),
        };
    }

    const preferred =
        services.find((svc) => svc.id === pokeServiceId) ??
        services.find((svc) => svc.listed_rate_kes !== null) ??
        services[0];

    return {
        serviceId: preferred ? String(preferred.id) : '',
        rate: preferred?.listed_rate_kes ? String(preferred.listed_rate_kes) : '',
    };
}

export default function ConversationsShow({
    conversation: initialConversation,
    messages: initialMessages,
    activeOrLatestLinkUp: initialLinkUp,
    services,
    hasActiveLinkUp: initialHasActiveLinkUp,
    graceClosesAt: initialGraceClosesAt,
}: Props) {
    const page = usePage<SharedProps & { errors?: Record<string, string> }>();
    const currentUser = page.props.auth.user;
    const pageErrors = page.props.errors ?? {};

    const [conversation, setConversation] = useState<ConversationDetail>(initialConversation);
    const [messages, setMessages] = useState<MessageItem[]>(initialMessages);
    const [linkUp, setLinkUp] = useState<LinkUpItem | null>(initialLinkUp);
    const [hasActiveLinkUp, setHasActiveLinkUp] = useState<boolean>(initialHasActiveLinkUp);
    const [graceClosesAt, setGraceClosesAt] = useState<string | null>(
        initialGraceClosesAt ?? initialConversation.grace_closes_at,
    );
    const [confirmingClose, setConfirmingClose] = useState(false);
    const [closing, setClosing] = useState(false);
    const [showProposeForm, setShowProposeForm] = useState(false);
    const [linkUpActionBusy, setLinkUpActionBusy] = useState<string | null>(null);
    const bottomRef = useRef<HTMLDivElement | null>(null);

    const initialDefaults = resolveInitialService(services, initialConversation.poke.service_id, initialLinkUp);

    const messageForm = useForm<{ body: string }>({ body: '' });
    const proposeForm = useForm<{
        service_id: string;
        agreed_rate_kes: string;
        meeting_note: string;
    }>({
        service_id: initialDefaults.serviceId,
        agreed_rate_kes: initialDefaults.rate,
        meeting_note: '',
    });

    useEffect(() => {
        setConversation(initialConversation);
    }, [initialConversation]);

    useEffect(() => {
        setMessages(initialMessages);
    }, [initialMessages]);

    useEffect(() => {
        setLinkUp(initialLinkUp);
    }, [initialLinkUp]);

    useEffect(() => {
        setHasActiveLinkUp(initialHasActiveLinkUp);
    }, [initialHasActiveLinkUp]);

    useEffect(() => {
        setGraceClosesAt(initialGraceClosesAt ?? initialConversation.grace_closes_at);
    }, [initialGraceClosesAt, initialConversation.grace_closes_at]);

    useEffect(() => {
        bottomRef.current?.scrollIntoView({ behavior: 'smooth' });
    }, [messages.length]);

    useEffect(() => {
        const echo = getEcho();
        if (!echo) {
            return;
        }

        const channelName = `conversations.${conversation.id}`;
        const channel = echo.private(channelName);

        channel.listen('MessageSent', (payload: MessageSentPayload) => {
            setMessages((current) => {
                if (current.some((msg) => msg.id === payload.id)) {
                    return current;
                }

                return [...current, payload];
            });
        });

        channel.listen('ConversationClosed', (payload: ConversationClosedPayload) => {
            setConversation((current) =>
                current.id === payload.conversation_id
                    ? {
                          ...current,
                          status: payload.status,
                          closed_by_id: payload.closed_by_id,
                          closed_at: payload.closed_at,
                      }
                    : current,
            );
            setConfirmingClose(false);
            setShowProposeForm(false);
        });

        channel.listen('LinkUpUpdated', (payload: LinkUpUpdatedPayload) => {
            if (payload.conversation_id !== conversation.id) {
                return;
            }

            const {
                worker_availability: _workerAvailability,
                conversation_grace_closes_at: nextGrace,
                ...item
            } = payload;

            setLinkUp(item);
            const active = isActiveStatus(item.status);
            setHasActiveLinkUp(active);
            setGraceClosesAt(nextGrace);
            setConversation((current) => ({
                ...current,
                grace_closes_at: nextGrace,
            }));

            if (active) {
                setShowProposeForm(false);
                setConfirmingClose(false);
            }
        });

        return () => {
            channel.stopListening('MessageSent');
            channel.stopListening('ConversationClosed');
            channel.stopListening('LinkUpUpdated');
            echo.leave(channelName);
        };
    }, [conversation.id]);

    const handleSendMessage = (event: FormEvent) => {
        event.preventDefault();
        if (conversation.status !== 'open' || messageForm.data.body.trim() === '') {
            return;
        }

        messageForm.post(`/conversations/${conversation.id}/messages`, {
            preserveScroll: true,
            onSuccess: () => {
                messageForm.reset('body');
            },
        });
    };

    const handleCloseConversation = () => {
        if (hasActiveLinkUp) {
            return;
        }

        setClosing(true);
        router.post(
            `/conversations/${conversation.id}/close`,
            {},
            {
                preserveScroll: true,
                onFinish: () => {
                    setClosing(false);
                    setConfirmingClose(false);
                },
            },
        );
    };

    const handleServiceChange = (serviceIdValue: string) => {
        proposeForm.setData('service_id', serviceIdValue);
        const selected = services.find((svc) => String(svc.id) === serviceIdValue);
        if (selected?.listed_rate_kes) {
            proposeForm.setData('agreed_rate_kes', String(selected.listed_rate_kes));
        }
    };

    const handleProposeSubmit = (event: FormEvent) => {
        event.preventDefault();
        const serviceId = Number(proposeForm.data.service_id);
        const agreedRate = Number(proposeForm.data.agreed_rate_kes);
        if (!Number.isFinite(serviceId) || serviceId <= 0 || !Number.isFinite(agreedRate) || agreedRate <= 0) {
            return;
        }

        proposeForm.transform((data) => ({
            service_id: Number(data.service_id),
            agreed_rate_kes: Number(data.agreed_rate_kes),
            meeting_note: data.meeting_note,
        }));

        proposeForm.post(`/conversations/${conversation.id}/link-ups`, {
            preserveScroll: true,
            onSuccess: () => {
                setShowProposeForm(false);
                proposeForm.setData('meeting_note', '');
            },
        });
    };

    const runLinkUpAction = (actionKey: string, method: 'post' | 'delete', url: string) => {
        setLinkUpActionBusy(actionKey);
        const options = {
            preserveScroll: true,
            onFinish: () => setLinkUpActionBusy(null),
        };

        if (method === 'delete') {
            router.delete(url, options);
            return;
        }

        router.post(url, {}, options);
    };

    const badge = statusBadge[conversation.status];
    const isOpen = conversation.status === 'open';
    const canProposeLinkUp = isOpen && !hasActiveLinkUp;
    const isCurrentUserWorker = currentUser?.id === conversation.worker_id;
    const isProposer = linkUp !== null && currentUser?.id === linkUp.proposer_id;
    const formattedGraceClosesAt = formatDateTime(graceClosesAt);

    return (
        <AppShell title={conversation.counterpart.display_name}>
            <section className="space-y-3 rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex items-center justify-between gap-2">
                    <Link
                        href="/conversations"
                        className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs font-medium text-zinc-200 transition hover:border-zinc-700 hover:text-white"
                    >
                        &larr; Conversations
                    </Link>

                    <div className="flex items-center gap-2">
                        <span
                            className={`rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${badge.className}`}
                        >
                            {badge.label}
                        </span>
                        {isOpen && !confirmingClose && (
                            <button
                                type="button"
                                disabled={hasActiveLinkUp}
                                title={
                                    hasActiveLinkUp
                                        ? 'Conversation cannot be closed while a Link-Up is active.'
                                        : 'Close Conversation'
                                }
                                onClick={() => setConfirmingClose(true)}
                                className="rounded-lg border border-zinc-700 bg-zinc-950 px-2.5 py-1 text-xs font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white disabled:cursor-not-allowed disabled:opacity-40"
                            >
                                Close
                            </button>
                        )}
                    </div>
                </div>

                <div>
                    <h1 className="text-base font-semibold text-white">{conversation.counterpart.display_name}</h1>
                    <p className="text-xs text-zinc-400">
                        {conversation.counterpart.role === 'sex_worker' ? 'Sex Worker' : 'Sex Enjoyer'}
                        {conversation.poke.service_name ? ` · ${conversation.poke.service_name}` : ''}
                    </p>
                </div>

                {pageErrors.conversation && (
                    <div
                        role="alert"
                        className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-3 text-xs text-rose-200"
                    >
                        {pageErrors.conversation}
                    </div>
                )}

                {pageErrors.link_up && (
                    <div
                        role="alert"
                        className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-3 text-xs text-rose-200"
                    >
                        {pageErrors.link_up}
                    </div>
                )}

                {confirmingClose && isOpen && !hasActiveLinkUp && (
                    <div className="space-y-2 rounded-xl border border-rose-500/30 bg-rose-500/10 p-3">
                        <p className="text-xs text-rose-100">
                            Close this Conversation? Neither participant will be able to send further messages.
                        </p>
                        <div className="flex items-center justify-end gap-2">
                            <button
                                type="button"
                                onClick={() => setConfirmingClose(false)}
                                className="rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-xs font-medium text-zinc-200 hover:text-white"
                            >
                                Cancel
                            </button>
                            <button
                                type="button"
                                disabled={closing}
                                onClick={handleCloseConversation}
                                className="rounded-lg bg-rose-500 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-50"
                            >
                                {closing ? 'Closing...' : 'Close Conversation'}
                            </button>
                        </div>
                    </div>
                )}

                {(conversation.poke.service_name || conversation.poke.note.trim() !== '') && (
                    <div className="rounded-xl border border-zinc-800 bg-zinc-950/70 p-3 text-xs">
                        <p className="font-medium text-zinc-300">
                            Opened from Poke
                            {conversation.poke.service_name ? ` · ${conversation.poke.service_name}` : ''}
                        </p>
                        {conversation.poke.note.trim() !== '' && (
                            <p className="mt-1 leading-5 text-zinc-400">{conversation.poke.note}</p>
                        )}
                    </div>
                )}
            </section>

            {/* Inline Link-Up Card & Proposal Controls */}
            <section
                aria-label="Link-Up"
                className="space-y-3 rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4"
            >
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                        <h2 className="text-xs font-semibold tracking-wide text-zinc-300 uppercase">Link-Up</h2>
                        <p className="text-[11px] text-zinc-500">
                            Agree on a Service and KES Rate. Payment is settled off-platform.
                        </p>
                    </div>

                    {canProposeLinkUp && (
                        <button
                            type="button"
                            onClick={() => setShowProposeForm((open) => !open)}
                            className="rounded-lg border border-rose-500/40 bg-rose-500/15 px-3 py-1.5 text-xs font-semibold text-rose-100 transition hover:bg-rose-500/25"
                        >
                            {showProposeForm
                                ? 'Hide Form'
                                : linkUp?.status === 'proposed'
                                  ? 'Counter-Propose'
                                  : 'Propose a Link-Up'}
                        </button>
                    )}
                </div>

                {linkUp && (
                    <div className="space-y-3 rounded-xl border border-zinc-800 bg-zinc-950/80 p-3.5">
                        <div className="flex flex-wrap items-start justify-between gap-2">
                            <div>
                                <p className="text-sm font-semibold text-white">{linkUp.service_name}</p>
                                <p className="text-xs font-medium text-rose-300">
                                    KES {linkUp.agreed_rate_kes.toLocaleString()}
                                </p>
                            </div>
                            <span
                                className={`rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${linkUpStatusBadge[linkUp.status].className}`}
                            >
                                {linkUpStatusBadge[linkUp.status].label}
                            </span>
                        </div>

                        <p className="text-[11px] text-zinc-400">
                            Proposed by {isProposer ? 'You' : conversation.counterpart.display_name}
                        </p>

                        {linkUp.meeting_note.trim() !== '' && (
                            <div className="rounded-lg border border-zinc-800/80 bg-zinc-900/60 p-2.5 text-xs text-zinc-300">
                                <p className="text-[10px] font-medium tracking-wide text-zinc-500 uppercase">
                                    Arrival Note
                                </p>
                                <p className="mt-1 leading-5 whitespace-pre-wrap">{linkUp.meeting_note}</p>
                            </div>
                        )}

                        {linkUp.status === 'proposed' && isOpen && (
                            <div className="flex flex-wrap items-center gap-2 pt-1">
                                {!isProposer ? (
                                    <>
                                        <button
                                            type="button"
                                            disabled={linkUpActionBusy !== null}
                                            onClick={() =>
                                                runLinkUpAction(
                                                    'confirm',
                                                    'post',
                                                    `/link-ups/${linkUp.id}/confirmation`,
                                                )
                                            }
                                            className="rounded-lg bg-emerald-500 px-3.5 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-emerald-400 disabled:opacity-50"
                                        >
                                            {linkUpActionBusy === 'confirm' ? 'Confirming...' : 'Confirm Link-Up'}
                                        </button>
                                        <button
                                            type="button"
                                            disabled={linkUpActionBusy !== null}
                                            onClick={() =>
                                                runLinkUpAction('decline', 'post', `/link-ups/${linkUp.id}/decline`)
                                            }
                                            className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3.5 py-2 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/20 disabled:opacity-50"
                                        >
                                            {linkUpActionBusy === 'decline' ? 'Declining...' : 'Decline'}
                                        </button>
                                    </>
                                ) : (
                                    <button
                                        type="button"
                                        disabled={linkUpActionBusy !== null}
                                        onClick={() => runLinkUpAction('withdraw', 'delete', `/link-ups/${linkUp.id}`)}
                                        className="rounded-lg border border-zinc-700 bg-zinc-900 px-3.5 py-2 text-xs font-semibold text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-50"
                                    >
                                        {linkUpActionBusy === 'withdraw' ? 'Withdrawing...' : 'Withdraw'}
                                    </button>
                                )}
                            </div>
                        )}

                        {linkUp.status === 'confirmed' && (
                            <div className="space-y-2 pt-1">
                                <p className="text-xs text-emerald-200/90">
                                    Link-Up confirmed! The Sex Worker is now marked Busy and hidden from Scans.
                                </p>
                                <div className="flex flex-wrap items-center gap-2">
                                    {isCurrentUserWorker && (
                                        <button
                                            type="button"
                                            disabled={linkUpActionBusy !== null}
                                            onClick={() =>
                                                runLinkUpAction('enroute', 'post', `/link-ups/${linkUp.id}/en-route`)
                                            }
                                            className="rounded-lg bg-sky-500 px-3.5 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-sky-400 disabled:opacity-50"
                                        >
                                            {linkUpActionBusy === 'enroute' ? 'Updating...' : 'On My Way'}
                                        </button>
                                    )}
                                    <button
                                        type="button"
                                        disabled={linkUpActionBusy !== null}
                                        onClick={() =>
                                            runLinkUpAction('cancel', 'post', `/link-ups/${linkUp.id}/cancellation`)
                                        }
                                        className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3.5 py-2 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/20 disabled:opacity-50"
                                    >
                                        {linkUpActionBusy === 'cancel' ? 'Cancelling...' : 'Cancel Link-Up'}
                                    </button>
                                </div>
                            </div>
                        )}

                        {linkUp.status === 'en_route' && (
                            <div className="space-y-2 pt-1">
                                <p className="text-xs text-sky-200/90">
                                    Sex Worker is En Route. Mark Arrived once you meet.
                                </p>
                                <div className="flex flex-wrap items-center gap-2">
                                    <button
                                        type="button"
                                        disabled={linkUpActionBusy !== null}
                                        onClick={() =>
                                            runLinkUpAction('arrive', 'post', `/link-ups/${linkUp.id}/arrival`)
                                        }
                                        className="rounded-lg bg-indigo-500 px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-indigo-400 disabled:opacity-50"
                                    >
                                        {linkUpActionBusy === 'arrive' ? 'Updating...' : 'Mark Arrived'}
                                    </button>
                                    <button
                                        type="button"
                                        disabled={linkUpActionBusy !== null}
                                        onClick={() =>
                                            runLinkUpAction('cancel', 'post', `/link-ups/${linkUp.id}/cancellation`)
                                        }
                                        className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3.5 py-2 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/20 disabled:opacity-50"
                                    >
                                        {linkUpActionBusy === 'cancel' ? 'Cancelling...' : 'Cancel Link-Up'}
                                    </button>
                                </div>
                            </div>
                        )}

                        {linkUp.status === 'arrived' && (
                            <div className="space-y-2 pt-1">
                                <p className="text-xs text-indigo-200/90">
                                    Arrival recorded. Mark Completed once the Link-Up finishes.
                                </p>
                                <div className="flex flex-wrap items-center gap-2">
                                    <button
                                        type="button"
                                        disabled={linkUpActionBusy !== null}
                                        onClick={() =>
                                            runLinkUpAction('complete', 'post', `/link-ups/${linkUp.id}/completion`)
                                        }
                                        className="rounded-lg bg-emerald-500 px-3.5 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-emerald-400 disabled:opacity-50"
                                    >
                                        {linkUpActionBusy === 'complete' ? 'Completing...' : 'Mark Completed'}
                                    </button>
                                </div>
                            </div>
                        )}

                        {(linkUp.status === 'completed' || linkUp.status === 'cancelled') && (
                            <div className="space-y-1 rounded-lg border border-zinc-800 bg-zinc-900/70 p-2.5 text-xs text-zinc-300">
                                <p className="font-medium text-white">
                                    {linkUp.status === 'completed' ? 'Link-Up Completed' : 'Link-Up Cancelled'}
                                </p>
                                {linkUp.status === 'cancelled' && linkUp.cancelled_while_en_route && (
                                    <p className="text-rose-200/90">
                                        Cancelled by the Sex Enjoyer after the Sex Worker was En Route.
                                    </p>
                                )}
                                {isOpen && (
                                    <p className="text-zinc-400">
                                        This Conversation remains open for a 24-hour grace window
                                        {formattedGraceClosesAt
                                            ? ` (auto-closes around ${formattedGraceClosesAt})`
                                            : ''}
                                        .
                                    </p>
                                )}
                            </div>
                        )}
                    </div>
                )}

                {showProposeForm && canProposeLinkUp && (
                    <form
                        onSubmit={handleProposeSubmit}
                        className="space-y-3 rounded-xl border border-zinc-800 bg-zinc-950/90 p-3.5"
                    >
                        <div className="space-y-1">
                            <label htmlFor="linkup-service" className="text-xs font-medium text-zinc-300">
                                Service
                            </label>
                            <select
                                id="linkup-service"
                                value={proposeForm.data.service_id}
                                onChange={(e) => handleServiceChange(e.target.value)}
                                className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-zinc-100 focus:border-rose-500 focus:outline-none"
                                required
                            >
                                <option value="">Select a Service</option>
                                {services.map((svc) => (
                                    <option key={svc.id} value={svc.id}>
                                        {svc.name}
                                        {svc.listed_rate_kes
                                            ? ` (Listed KES ${svc.listed_rate_kes.toLocaleString()})`
                                            : ''}
                                    </option>
                                ))}
                            </select>
                            {proposeForm.errors.service_id && (
                                <p className="text-xs text-rose-300">{proposeForm.errors.service_id}</p>
                            )}
                        </div>

                        <div className="space-y-1">
                            <label htmlFor="linkup-rate" className="text-xs font-medium text-zinc-300">
                                Agreed Rate (KES)
                            </label>
                            <input
                                id="linkup-rate"
                                type="number"
                                min={1}
                                step={1}
                                value={proposeForm.data.agreed_rate_kes}
                                onChange={(e) => proposeForm.setData('agreed_rate_kes', e.target.value)}
                                placeholder="e.g. 3500"
                                className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-zinc-100 placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                required
                            />
                            {proposeForm.errors.agreed_rate_kes && (
                                <p className="text-xs text-rose-300">{proposeForm.errors.agreed_rate_kes}</p>
                            )}
                        </div>

                        <div className="space-y-1">
                            <div className="flex items-center justify-between">
                                <label htmlFor="linkup-note" className="text-xs font-medium text-zinc-300">
                                    Arrival Note (optional)
                                </label>
                                <span className="text-[11px] text-zinc-500">
                                    {proposeForm.data.meeting_note.length}/500
                                </span>
                            </div>
                            <textarea
                                id="linkup-note"
                                rows={2}
                                maxLength={500}
                                value={proposeForm.data.meeting_note}
                                onChange={(e) => proposeForm.setData('meeting_note', e.target.value)}
                                placeholder="Gate code, apartment instructions, or timing note..."
                                className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-zinc-100 placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                            />
                            {proposeForm.errors.meeting_note && (
                                <p className="text-xs text-rose-300">{proposeForm.errors.meeting_note}</p>
                            )}
                        </div>

                        <div className="flex items-center justify-end gap-2">
                            <button
                                type="button"
                                onClick={() => setShowProposeForm(false)}
                                className="rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-300 hover:text-white"
                            >
                                Cancel
                            </button>
                            <button
                                type="submit"
                                disabled={
                                    proposeForm.processing ||
                                    proposeForm.data.service_id === '' ||
                                    proposeForm.data.agreed_rate_kes === ''
                                }
                                className="rounded-lg bg-rose-500 px-3.5 py-1.5 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-50"
                            >
                                {proposeForm.processing
                                    ? 'Submitting...'
                                    : linkUp?.status === 'proposed'
                                      ? 'Send Counter-Proposal'
                                      : 'Send Proposal'}
                            </button>
                        </div>
                    </form>
                )}
            </section>

            {/* Timeline container */}
            <section
                aria-label="Conversation messages"
                className="flex min-h-[20rem] flex-col space-y-3 rounded-2xl border border-zinc-800/80 bg-zinc-900/40 p-4"
            >
                {messages.length === 0 ? (
                    <div className="flex flex-1 flex-col items-center justify-center py-8 text-center">
                        <p className="text-sm font-medium text-zinc-300">Conversation is open</p>
                        <p className="mt-1 max-w-xs text-xs text-zinc-500">
                            Send a text message below to discuss Services, KES Rates, and timing. Payment is settled
                            off-platform.
                        </p>
                    </div>
                ) : (
                    <div className="space-y-3">
                        {messages.map((message) => {
                            const isMine = currentUser?.id === message.sender_id;

                            return (
                                <div
                                    key={message.id}
                                    className={`flex flex-col ${isMine ? 'items-end' : 'items-start'}`}
                                >
                                    <div
                                        className={`max-w-[85%] rounded-2xl px-3.5 py-2.5 text-sm leading-6 ${
                                            isMine
                                                ? 'rounded-br-sm bg-rose-500 text-white'
                                                : 'rounded-bl-sm border border-zinc-800 bg-zinc-900 text-zinc-100'
                                        }`}
                                    >
                                        <p className="break-words whitespace-pre-wrap">{message.body}</p>
                                    </div>
                                    <span className="mt-1 px-1 text-[10px] text-zinc-500">
                                        {isMine ? 'You' : message.sender_display_name} ·{' '}
                                        {formatTime(message.created_at)}
                                    </span>
                                </div>
                            );
                        })}
                        <div ref={bottomRef} />
                    </div>
                )}
            </section>

            {isOpen ? (
                <form
                    onSubmit={handleSendMessage}
                    className="space-y-2 rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-3"
                >
                    <div className="flex items-center justify-between">
                        <label htmlFor="message-body" className="text-xs font-medium text-zinc-400">
                            Text message
                        </label>
                        <span className="text-[11px] text-zinc-500">{messageForm.data.body.length}/2000</span>
                    </div>

                    <textarea
                        id="message-body"
                        rows={2}
                        maxLength={2000}
                        value={messageForm.data.body}
                        onChange={(e) => messageForm.setData('body', e.target.value)}
                        placeholder="Write a message..."
                        className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100 placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                    />

                    {messageForm.errors.body && <p className="text-xs text-rose-300">{messageForm.errors.body}</p>}

                    <div className="flex items-center justify-between gap-2">
                        <span className="text-[11px] text-zinc-500">Text-only Conversation</span>
                        <button
                            type="submit"
                            disabled={messageForm.processing || messageForm.data.body.trim() === ''}
                            className="rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:cursor-not-allowed disabled:opacity-50"
                        >
                            {messageForm.processing ? 'Sending...' : 'Send Message'}
                        </button>
                    </div>
                </form>
            ) : (
                <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4 text-center">
                    <p className="text-xs font-medium text-zinc-300">This Conversation is {conversation.status}.</p>
                    <p className="mt-1 text-xs text-zinc-500">New messages can no longer be sent.</p>
                </section>
            )}
        </AppShell>
    );
}
