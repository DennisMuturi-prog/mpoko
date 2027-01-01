import { Link, router, usePage } from '@inertiajs/react';
import { useEffect, useRef, useState } from 'react';

import { ServiceBundleDisplay } from '@/components/ServiceBundleDisplay';
import { setLiveFlash } from '@/layouts/AppShell';
import { getEcho, isEchoConnected } from '@/lib/echo';
import { readLastScanUrl } from '@/lib/scanState';
import type { PokeStatus, PokeUpdatedPayload, SentPokeItem, SharedProps } from '@/types/mpoko';

interface Props {
    pokes: SentPokeItem[];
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

export default function EnjoyerPokes({ pokes: initialPokes }: Props) {
    const { props } = usePage<SharedProps & { errors?: Record<string, string> }>();
    const pokeError = props.errors?.poke;
    const userId = props.auth.user?.id ?? null;
    const [pokes, setPokes] = useState<SentPokeItem[]>(initialPokes);
    const [withdrawingId, setWithdrawingId] = useState<number | null>(null);
    const pokesRef = useRef<SentPokeItem[]>(initialPokes);

    useEffect(() => {
        pokesRef.current = initialPokes;
        setPokes(initialPokes);
    }, [initialPokes]);

    useEffect(() => {
        pokesRef.current = pokes;
    }, [pokes]);

    const hasPendingPokes = pokes.some((poke) => poke.status === 'pending');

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
        channel.listen('PokeUpdated', (payload: PokeUpdatedPayload) => {
            router.flushAll();
            const matched = pokesRef.current.find((poke) => poke.id === payload.id);

            if (payload.status === 'accepted') {
                setLiveFlash({
                    status: matched
                        ? `${matched.worker_display_name} accepted your Poke! Open the Conversation to start chatting.`
                        : 'Your Poke was accepted! Open the Conversation to start chatting.',
                });
            } else {
                setLiveFlash({ status: null });
            }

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

        const interval = hasPendingPokes
            ? window.setInterval(() => {
                  if (!isEchoConnected()) {
                      reloadPokes();
                  }
              }, 3000)
            : null;

        return () => {
            window.removeEventListener('focus', reloadPokes);
            document.removeEventListener('visibilitychange', handleVisibilityChange);
            if (interval !== null) {
                window.clearInterval(interval);
            }
        };
    }, [userId, hasPendingPokes]);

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
            setLiveFlash({ status: null });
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

    const handleWithdraw = (pokeId: number) => {
        setWithdrawingId(pokeId);
        router.delete(`/pokes/${pokeId}`, {
            preserveScroll: true,
            onFinish: () => setWithdrawingId(null),
        });
    };

    const scanHref = readLastScanUrl(userId) ?? '/scan';

    return (
        <>
            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex items-center justify-between gap-2">
                    <div>
                        <h1 className="text-lg font-semibold tracking-tight text-white">Your Pokes</h1>
                        <p className="mt-0.5 text-xs text-zinc-400">
                            Track responses in real time. Unanswered Pokes expire after 30 minutes.
                        </p>
                    </div>
                    <Link
                        href={scanHref}
                        prefetch={['hover', 'click']}
                        cacheFor={['10s', '30s']}
                        className="shrink-0 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs font-medium text-zinc-200 transition hover:border-zinc-700 hover:text-white"
                    >
                        Back to Scan
                    </Link>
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
                    <p className="text-sm font-medium text-zinc-200">No Pokes sent yet</p>
                    <p className="mt-1 text-xs text-zinc-400">
                        Run a Scan to discover Online Sex Workers nearby and send a Poke to open a Conversation.
                    </p>
                    <Link
                        href={scanHref}
                        prefetch={['hover', 'click']}
                        cacheFor={['10s', '30s']}
                        className="mt-4 inline-flex items-center justify-center rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-400"
                    >
                        Start a Scan
                    </Link>
                </section>
            ) : (
                <ul className="space-y-3">
                    {pokes.map((poke) => {
                        const badge = statusBadge[poke.status];

                        return (
                            <li
                                key={poke.id}
                                className="space-y-3 rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4"
                            >
                                <div className="flex items-start justify-between gap-3">
                                    <div className="min-w-0">
                                        <Link
                                            href={`/workers/${poke.worker_id}`}
                                            prefetch={['hover', 'click']}
                                            cacheFor={['10s', '30s']}
                                            className="truncate text-sm font-semibold text-white hover:text-rose-300"
                                        >
                                            {poke.worker_display_name}
                                        </Link>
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

                                {poke.note.trim() !== '' && (
                                    <p className="rounded-xl border border-zinc-800/80 bg-zinc-950/70 px-3 py-2 text-xs leading-5 text-zinc-200">
                                        {poke.note}
                                    </p>
                                )}

                                <div className="flex items-center justify-between gap-2 text-[11px] text-zinc-500">
                                    <span>Sent at {formatTime(poke.created_at)}</span>
                                    {poke.status === 'pending' ? (
                                        <span>Expires at {formatTime(poke.expires_at)}</span>
                                    ) : poke.responded_at ? (
                                        <span>Updated at {formatTime(poke.responded_at)}</span>
                                    ) : null}
                                </div>

                                {poke.status === 'pending' && (
                                    <div className="flex items-center justify-end gap-2 border-t border-zinc-800/80 pt-3">
                                        <button
                                            type="button"
                                            disabled={withdrawingId === poke.id}
                                            onClick={() => handleWithdraw(poke.id)}
                                            className="rounded-xl border border-zinc-700 bg-zinc-950 px-3.5 py-2 text-xs font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-50"
                                        >
                                            {withdrawingId === poke.id ? 'Withdrawing...' : 'Withdraw Poke'}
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
