import { Link, router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { SafetyActions } from '@/components/SafetyActions';
import { ServiceBundleDisplay } from '@/components/ServiceBundleDisplay';
import { getEcho, isEchoConnected } from '@/lib/echo';
import type { IncomingPokeItem, PokeCreatedPayload, PokeStatus, PokeUpdatedPayload, SharedProps } from '@/types/mpoko';

interface Props {
    pokes: IncomingPokeItem[];
}

const statusBadge: Record<PokeStatus, { label: string; className: string }> = {
    pending: {
        label: 'Pending',
        className: 'border-amber-500/30 bg-amber-500/10 text-amber-200',
    },
    accepted: {
        label: 'Accepted',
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
    expired: {
        label: 'Expired',
        className: 'border-zinc-700 bg-zinc-800/80 text-zinc-400',
    },
};

function formatTime(iso: string): string {
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) {
        return '';
    }

    return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

export default function WorkerPokes({ pokes: initialPokes }: Props) {
    const { props } = usePage<SharedProps & { errors?: Record<string, string> }>();
    const pokeError = props.errors?.poke;
    const userId = props.auth.user?.id ?? null;
    const [pokes, setPokes] = useState<IncomingPokeItem[]>(initialPokes);
    const [busyAction, setBusyAction] = useState<{ id: number; type: 'accept' | 'decline' } | null>(null);

    useEffect(() => {
        setPokes(initialPokes);
    }, [initialPokes]);

    useEffect(() => {
        if (!userId) {
            return;
        }

        const echo = getEcho();
        if (!echo) {
            return;
        }

        const channelName = `users.${userId}`;
        const channel = echo.private(channelName);

        channel.listen('PokeCreated', (payload: PokeCreatedPayload) => {
            router.flushAll();
            setPokes((current) => {
                if (current.some((item) => item.id === payload.id)) {
                    return current;
                }

                const incoming: IncomingPokeItem = {
                    ...payload,
                    responded_at: null,
                    conversation_id: null,
                };

                return [incoming, ...current];
            });
        });

        channel.listen('PokeUpdated', (payload: PokeUpdatedPayload) => {
            router.flushAll();
            setPokes((current) =>
                current.map((poke) =>
                    poke.id === payload.id
                        ? {
                              ...poke,
                              status: payload.status,
                              conversation_id: payload.conversation_id ?? poke.conversation_id,
                              responded_at: payload.responded_at ?? poke.responded_at,
                          }
                        : poke,
                ),
            );
        });

        channel.listen('LinkUpUpdated', () => {
            router.flushAll();
        });

        return () => {
            channel.stopListening('PokeCreated');
            channel.stopListening('PokeUpdated');
            channel.stopListening('LinkUpUpdated');
            echo.leave(channelName);
        };
    }, [userId]);

    useEffect(() => {
        if (!userId || typeof window === 'undefined') {
            return;
        }

        let reloading = false;
        const reloadPokes = () => {
            if (reloading || document.visibilityState !== 'visible') {
                return;
            }
            reloading = true;
            router.reload({
                only: ['pokes'],
                onFinish: () => {
                    reloading = false;
                },
            });
        };

        const handleVisibilityChange = () => {
            if (document.visibilityState === 'visible') {
                reloadPokes();
            }
        };

        window.addEventListener('focus', reloadPokes);
        document.addEventListener('visibilitychange', handleVisibilityChange);

        const interval = window.setInterval(() => {
            if (!isEchoConnected()) {
                reloadPokes();
            }
        }, 4000);

        return () => {
            window.removeEventListener('focus', reloadPokes);
            document.removeEventListener('visibilitychange', handleVisibilityChange);
            window.clearInterval(interval);
        };
    }, [userId]);

    useEffect(() => {
        if (typeof window === 'undefined') {
            return;
        }

        const expiryTimes = pokes
            .filter((poke) => poke.status === 'pending')
            .map((poke) => Date.parse(poke.expires_at))
            .filter((ms) => !Number.isNaN(ms));
        if (expiryTimes.length === 0) {
            return;
        }

        const earliestMs = Math.min(...expiryTimes);
        const delayMs = Math.min(Math.max(0, earliestMs - Date.now()), 2_147_483_647);

        const timer = window.setTimeout(() => {
            const nowMs = Date.now();
            router.flushAll();
            setPokes((current) =>
                current.map((poke) => {
                    if (poke.status !== 'pending') {
                        return poke;
                    }
                    const exp = Date.parse(poke.expires_at);
                    if (Number.isNaN(exp) || exp > nowMs) {
                        return poke;
                    }

                    return {
                        ...poke,
                        status: 'expired',
                        responded_at: poke.responded_at ?? poke.expires_at,
                    };
                }),
            );
        }, delayMs);

        return () => {
            window.clearTimeout(timer);
        };
    }, [pokes]);

    const handleAccept = (pokeId: number) => {
        setBusyAction({ id: pokeId, type: 'accept' });
        router.post(
            `/worker/pokes/${pokeId}/acceptance`,
            {},
            {
                preserveScroll: true,
                onFinish: () => setBusyAction(null),
            },
        );
    };

    const handleDecline = (pokeId: number) => {
        setBusyAction({ id: pokeId, type: 'decline' });
        router.post(
            `/worker/pokes/${pokeId}/decline`,
            {},
            {
                preserveScroll: true,
                onFinish: () => setBusyAction(null),
            },
        );
    };

    const pendingCount = pokes.filter((p) => p.status === 'pending').length;

    return (
        <>
            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex items-center justify-between gap-2">
                    <div>
                        <h1 className="text-lg font-semibold tracking-tight text-white">Incoming Pokes</h1>
                        <p className="mt-0.5 text-xs text-zinc-400">
                            Review each Sex Enjoyer before opening a Conversation. Declining starts a 24-hour cooldown.
                        </p>
                    </div>
                    <span className="shrink-0 rounded-full border border-amber-500/30 bg-amber-500/10 px-2.5 py-1 text-xs font-medium text-amber-200">
                        {pendingCount} Pending
                    </span>
                </div>
            </section>

            {pokeError && (
                <div
                    role="alert"
                    className="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-xs leading-5 text-rose-200"
                >
                    {pokeError}
                </div>
            )}

            {pokes.length === 0 ? (
                <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-6 text-center">
                    <p className="text-sm font-medium text-zinc-200">No incoming Pokes yet</p>
                    <p className="mt-1 text-xs text-zinc-400">
                        Go Online from your dashboard so nearby Sex Enjoyers can discover your profile in Scans and send
                        a Poke.
                    </p>
                    <Link
                        href="/worker"
                        prefetch={['hover', 'click']}
                        cacheFor={['10s', '30s']}
                        className="mt-4 inline-flex items-center justify-center rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-400"
                    >
                        Sex Worker Dashboard
                    </Link>
                </section>
            ) : (
                <ul className="space-y-3">
                    {pokes.map((poke) => {
                        const badge = statusBadge[poke.status];
                        const isBusy = busyAction?.id === poke.id;

                        return (
                            <li
                                key={poke.id}
                                className="space-y-3 rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4"
                            >
                                <div className="flex items-start justify-between gap-3">
                                    <div className="min-w-0">
                                        <h2 className="truncate text-sm font-semibold text-white">
                                            {poke.display_name}
                                            {poke.age > 0 ? `, ${poke.age}` : ''}
                                        </h2>
                                        {poke.service_bundle === null && (
                                            <p className="mt-0.5 text-xs text-zinc-400">General Poke</p>
                                        )}
                                    </div>
                                    <span
                                        className={`shrink-0 rounded-full border px-2.5 py-0.5 text-[11px] font-medium ${badge.className}`}
                                    >
                                        {badge.label}
                                    </span>
                                </div>

                                {poke.service_bundle !== null && <ServiceBundleDisplay bundle={poke.service_bundle} />}

                                <div className="grid grid-cols-3 gap-2 rounded-xl border border-zinc-800 bg-zinc-950/70 p-2.5 text-center">
                                    <div>
                                        <p className="text-[11px] text-zinc-500">Rating</p>
                                        <p className="mt-0.5 text-xs font-semibold text-zinc-100">
                                            {poke.rating_count > 0 && poke.rating_average !== null
                                                ? `★ ${poke.rating_average.toFixed(1)} (${poke.rating_count})`
                                                : 'New'}
                                        </p>
                                    </div>
                                    <div>
                                        <p className="text-[11px] text-zinc-500">Link-Ups</p>
                                        <p className="mt-0.5 text-xs font-semibold text-zinc-100">
                                            {poke.completed_link_ups_count}
                                        </p>
                                    </div>
                                    <div>
                                        <p className="text-[11px] text-zinc-500">En-Route Cancels</p>
                                        <p className="mt-0.5 text-xs font-semibold text-zinc-100">
                                            {poke.en_route_cancellations_count}
                                        </p>
                                    </div>
                                </div>

                                {poke.note.trim() !== '' && (
                                    <p className="rounded-xl border border-zinc-800/80 bg-zinc-950/70 px-3 py-2 text-xs leading-5 text-zinc-200">
                                        {poke.note}
                                    </p>
                                )}

                                <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] text-zinc-500">
                                    <div className="flex items-center gap-2">
                                        <span>Received at {formatTime(poke.created_at)}</span>
                                        {poke.status === 'pending' ? (
                                            <span>· Expires at {formatTime(poke.expires_at)}</span>
                                        ) : poke.responded_at ? (
                                            <span>· Updated at {formatTime(poke.responded_at)}</span>
                                        ) : null}
                                    </div>
                                    <SafetyActions
                                        targetUserId={poke.enjoyer_id}
                                        targetDisplayName={poke.display_name}
                                        conversationId={poke.conversation_id}
                                        compact
                                    />
                                </div>

                                {poke.status === 'pending' && (
                                    <div className="grid grid-cols-2 gap-2 border-t border-zinc-800/80 pt-3">
                                        <button
                                            type="button"
                                            disabled={isBusy}
                                            onClick={() => handleDecline(poke.id)}
                                            className="rounded-xl border border-zinc-700 bg-zinc-950 px-3 py-2.5 text-xs font-semibold text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-50"
                                        >
                                            {isBusy && busyAction?.type === 'decline' ? 'Declining...' : 'Decline'}
                                        </button>
                                        <button
                                            type="button"
                                            disabled={isBusy}
                                            onClick={() => handleAccept(poke.id)}
                                            className="rounded-xl bg-rose-500 px-3 py-2.5 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-50"
                                        >
                                            {isBusy && busyAction?.type === 'accept' ? 'Accepting...' : 'Accept Poke'}
                                        </button>
                                    </div>
                                )}

                                {poke.status === 'accepted' && poke.conversation_id !== null && (
                                    <div className="border-t border-zinc-800/80 pt-3">
                                        <Link
                                            href={`/conversations/${poke.conversation_id}`}
                                            prefetch={['hover', 'click']}
                                            cacheFor={['10s', '30s']}
                                            className="inline-flex w-full items-center justify-center rounded-xl bg-rose-500 px-4 py-2.5 text-xs font-semibold text-white transition hover:bg-rose-400"
                                        >
                                            Open Conversation
                                        </Link>
                                    </div>
                                )}
                            </li>
                        );
                    })}
                </ul>
            )}
        </>
    );
}
