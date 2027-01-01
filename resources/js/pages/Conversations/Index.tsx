import { Link, router, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { ServiceBundleDisplay } from '@/components/ServiceBundleDisplay';
import { getEcho } from '@/lib/echo';
import type { ConversationClosedPayload, ConversationListItem, ConversationStatus, SharedProps } from '@/types/mpoko';

interface Props {
    conversations: ConversationListItem[];
}

const statusBadge: Record<ConversationStatus, { label: string; className: string }> = {
    open: {
        label: 'Open',
        className: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200',
    },
    closed: {
        label: 'Closed',
        className: 'border-zinc-700 bg-zinc-800/80 text-zinc-400',
    },
    blocked: {
        label: 'Blocked',
        className: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
    },
};

function getInitials(displayName: string): string {
    const parts = displayName.trim().split(/\s+/).filter(Boolean);
    if (parts.length === 0) {
        return '?';
    }
    if (parts.length === 1) {
        return parts[0].slice(0, 2).toUpperCase();
    }
    return `${parts[0][0] ?? ''}${parts[1][0] ?? ''}`.toUpperCase();
}

function formatInboxTimestamp(iso: string | null): string {
    if (!iso) {
        return '';
    }
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) {
        return '';
    }

    const now = new Date();
    const isSameDay =
        date.getFullYear() === now.getFullYear() &&
        date.getMonth() === now.getMonth() &&
        date.getDate() === now.getDate();

    if (isSameDay) {
        return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
    }

    const yesterday = new Date(now);
    yesterday.setDate(now.getDate() - 1);
    const isYesterday =
        date.getFullYear() === yesterday.getFullYear() &&
        date.getMonth() === yesterday.getMonth() &&
        date.getDate() === yesterday.getDate();

    if (isYesterday) {
        return 'Yesterday';
    }

    return date.toLocaleDateString([], { month: 'short', day: 'numeric' });
}

export default function ConversationsIndex({ conversations: initialConversations }: Props) {
    const { props } = usePage<SharedProps>();
    const user = props.auth.user;
    const [conversations, setConversations] = useState<ConversationListItem[]>(initialConversations);

    useEffect(() => {
        setConversations(initialConversations);
    }, [initialConversations]);

    useEffect(() => {
        if (!user) {
            return;
        }

        const echo = getEcho();
        if (!echo) {
            return;
        }

        const channelName = `users.${user.id}`;
        const channel = echo.private(channelName);
        channel.listen('ConversationClosed', (payload: ConversationClosedPayload) => {
            router.flushAll();
            setConversations((current) =>
                current.map((conv) =>
                    conv.id === payload.conversation_id
                        ? { ...conv, status: payload.status, closed_at: payload.closed_at }
                        : conv,
                ),
            );
        });
        channel.listen('LinkUpUpdated', () => {
            router.flushAll();
        });

        return () => {
            channel.stopListening('ConversationClosed');
            channel.stopListening('LinkUpUpdated');
            echo.leave(channelName);
        };
    }, [user]);

    const pokesHref = user?.role === 'sex_worker' ? '/worker/pokes' : '/pokes';
    const openCount = conversations.filter((conv) => conv.status === 'open').length;

    return (
        <>
            <section className="flex items-center justify-between gap-3 px-1">
                <div>
                    <div className="flex items-center gap-2">
                        <h1 className="text-lg font-semibold tracking-tight text-white">Conversations</h1>
                        {openCount > 0 && (
                            <span className="rounded-full bg-rose-500/15 px-2 py-0.5 text-[11px] font-semibold text-rose-300">
                                {openCount} active
                            </span>
                        )}
                    </div>
                    <p className="mt-0.5 text-xs text-zinc-400">Private chats for Services, Rates, and Link-Ups.</p>
                </div>
                <Link
                    href={pokesHref}
                    prefetch={['hover', 'click']}
                    cacheFor={['10s', '30s']}
                    className="shrink-0 rounded-full border border-zinc-800 bg-zinc-900 px-3.5 py-1.5 text-xs font-medium text-zinc-200 transition hover:border-zinc-700 hover:bg-zinc-800 hover:text-white"
                >
                    View Pokes
                </Link>
            </section>

            {conversations.length === 0 ? (
                <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/50 px-6 py-10 text-center">
                    <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full border border-zinc-800 bg-zinc-950 text-zinc-400">
                        <svg
                            viewBox="0 0 24 24"
                            fill="none"
                            aria-hidden="true"
                            className="h-5 w-5"
                            stroke="currentColor"
                            strokeWidth={1.75}
                        >
                            <path
                                strokeLinecap="round"
                                strokeLinejoin="round"
                                d="M21 11.5a8.38 8.38 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.38 8.38 0 0 1-3.8-.9L3 21l1.9-5.7a8.38 8.38 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.38 8.38 0 0 1 3.8-.9h.5a8.48 8.48 0 0 1 8 8v.5Z"
                            />
                        </svg>
                    </div>
                    <p className="mt-3 text-sm font-medium text-zinc-200">No Conversations yet</p>
                    <p className="mx-auto mt-1 max-w-xs text-xs leading-5 text-zinc-400">
                        {user?.role === 'sex_worker'
                            ? 'Accept an incoming Poke to open a private chat.'
                            : 'Send a Poke to an Online Sex Worker to start chatting once they accept.'}
                    </p>
                    <Link
                        href={pokesHref}
                        prefetch={['hover', 'click']}
                        cacheFor={['10s', '30s']}
                        className="mt-4 inline-flex items-center justify-center rounded-full bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-400"
                    >
                        Go to Pokes
                    </Link>
                </section>
            ) : (
                <ul className="divide-y divide-zinc-800/70 overflow-hidden rounded-2xl border border-zinc-800/80 bg-zinc-900/40">
                    {conversations.map((conv) => {
                        const badge = statusBadge[conv.status];
                        const isOpen = conv.status === 'open';
                        const isWorkerCounterpart = conv.counterpart_role === 'sex_worker';
                        const senderPrefix =
                            conv.last_message_sender_display_name &&
                            user &&
                            conv.last_message_sender_display_name === user.display_name
                                ? 'You'
                                : conv.last_message_sender_display_name;

                        return (
                            <li key={conv.id}>
                                <Link
                                    href={`/conversations/${conv.id}`}
                                    prefetch={['hover', 'click']}
                                    cacheFor={['10s', '30s']}
                                    className="group flex items-center gap-3.5 px-3.5 py-3 transition hover:bg-zinc-900/90 active:bg-zinc-900"
                                >
                                    <div className="relative shrink-0">
                                        <div
                                            className={`flex h-12 w-12 items-center justify-center rounded-full border text-sm font-semibold tracking-wide ${
                                                conv.status === 'blocked'
                                                    ? 'border-rose-500/30 bg-rose-500/10 text-rose-200'
                                                    : isWorkerCounterpart
                                                      ? 'border-rose-500/35 bg-gradient-to-br from-rose-500/20 to-zinc-900 text-rose-100'
                                                      : 'border-zinc-700/80 bg-gradient-to-br from-zinc-800 to-zinc-900 text-zinc-100'
                                            }`}
                                        >
                                            {getInitials(conv.counterpart_display_name)}
                                        </div>
                                        {isOpen && (
                                            <span
                                                aria-hidden="true"
                                                className="absolute right-0 bottom-0 h-3 w-3 rounded-full border-2 border-zinc-950 bg-emerald-400"
                                            />
                                        )}
                                    </div>

                                    <div className="min-w-0 flex-1 space-y-1">
                                        <div className="flex items-center justify-between gap-2">
                                            <div className="flex min-w-0 items-center gap-2">
                                                <p
                                                    className={`truncate text-sm font-semibold ${
                                                        isOpen ? 'text-white' : 'text-zinc-300'
                                                    }`}
                                                >
                                                    {conv.counterpart_display_name}
                                                </p>
                                                {!isOpen && (
                                                    <span
                                                        className={`shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-medium ${badge.className}`}
                                                    >
                                                        {badge.label}
                                                    </span>
                                                )}
                                            </div>
                                            <span className="shrink-0 text-[11px] text-zinc-500">
                                                {formatInboxTimestamp(conv.last_message_at ?? conv.updated_at)}
                                            </span>
                                        </div>

                                        <p
                                            className={`truncate text-xs ${
                                                conv.last_message_body ? 'text-zinc-300' : 'text-zinc-500 italic'
                                            }`}
                                        >
                                            {conv.last_message_body ? (
                                                <>
                                                    {senderPrefix && (
                                                        <span className="font-medium text-zinc-400">
                                                            {senderPrefix}:{' '}
                                                        </span>
                                                    )}
                                                    {conv.last_message_body}
                                                </>
                                            ) : (
                                                'Conversation opened — say hi'
                                            )}
                                        </p>

                                        {conv.service_bundle && conv.service_bundle.items.length > 0 && (
                                            <p className="truncate text-[11px] text-zinc-500">
                                                <ServiceBundleDisplay bundle={conv.service_bundle} variant="compact" />
                                            </p>
                                        )}
                                    </div>

                                    <svg
                                        viewBox="0 0 20 20"
                                        fill="none"
                                        aria-hidden="true"
                                        className="h-4 w-4 shrink-0 text-zinc-600 transition group-hover:translate-x-0.5 group-hover:text-zinc-400"
                                        stroke="currentColor"
                                        strokeWidth={1.75}
                                    >
                                        <path
                                            strokeLinecap="round"
                                            strokeLinejoin="round"
                                            d="m7.5 4.5 5.5 5.5-5.5 5.5"
                                        />
                                    </svg>
                                </Link>
                            </li>
                        );
                    })}
                </ul>
            )}
        </>
    );
}
