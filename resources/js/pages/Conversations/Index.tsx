import { Link, usePage } from '@inertiajs/react';
import { useEffect, useState } from 'react';

import { ServiceBundleDisplay } from '@/components/ServiceBundleDisplay';
import { AppShell } from '@/layouts/AppShell';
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
        className: 'border-zinc-700 bg-zinc-800/80 text-zinc-300',
    },
    blocked: {
        label: 'Blocked',
        className: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
    },
};

function formatTime(iso: string | null): string {
    if (!iso) {
        return '';
    }
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) {
        return '';
    }

    return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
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
            setConversations((current) =>
                current.map((conv) =>
                    conv.id === payload.conversation_id
                        ? { ...conv, status: payload.status, closed_at: payload.closed_at }
                        : conv,
                ),
            );
        });

        return () => {
            channel.stopListening('ConversationClosed');
            echo.leave(channelName);
        };
    }, [user]);

    const pokesHref = user?.role === 'sex_worker' ? '/worker/pokes' : '/pokes';

    return (
        <AppShell title="Conversations">
            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex items-center justify-between gap-2">
                    <div>
                        <h1 className="text-lg font-semibold tracking-tight text-white">Conversations</h1>
                        <p className="mt-0.5 text-xs text-zinc-400">
                            Negotiate Services, Rates, and timing in private text Conversations.
                        </p>
                    </div>
                    <Link
                        href={pokesHref}
                        className="shrink-0 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs font-medium text-zinc-200 transition hover:border-zinc-700 hover:text-white"
                    >
                        View Pokes
                    </Link>
                </div>
            </section>

            {conversations.length === 0 ? (
                <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-6 text-center">
                    <p className="text-sm font-medium text-zinc-200">No Conversations yet</p>
                    <p className="mt-1 text-xs text-zinc-400">
                        {user?.role === 'sex_worker'
                            ? 'Accept an incoming Poke to open a Conversation.'
                            : 'Send a Poke to an Online Sex Worker to open a Conversation once they accept.'}
                    </p>
                    <Link
                        href={pokesHref}
                        className="mt-4 inline-flex items-center justify-center rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-400"
                    >
                        Go to Pokes
                    </Link>
                </section>
            ) : (
                <ul className="space-y-2.5">
                    {conversations.map((conv) => {
                        const badge = statusBadge[conv.status];

                        return (
                            <li key={conv.id}>
                                <Link
                                    href={`/conversations/${conv.id}`}
                                    className="block space-y-2 rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4 transition hover:border-zinc-700 hover:bg-zinc-900"
                                >
                                    <div className="flex items-start justify-between gap-3">
                                        <div className="min-w-0">
                                            <p className="truncate text-sm font-semibold text-white">
                                                {conv.counterpart_display_name}
                                            </p>
                                            <p className="mt-0.5 truncate text-[11px] text-zinc-400">
                                                {conv.counterpart_role === 'sex_worker' ? 'Sex Worker' : 'Sex Enjoyer'}
                                                {conv.service_bundle && conv.service_bundle.items.length > 0 && (
                                                    <>
                                                        {' · '}
                                                        <ServiceBundleDisplay
                                                            bundle={conv.service_bundle}
                                                            variant="compact"
                                                        />
                                                    </>
                                                )}
                                            </p>
                                        </div>
                                        <div className="flex shrink-0 flex-col items-end gap-1">
                                            <span
                                                className={`rounded-full border px-2 py-0.5 text-[10px] font-medium ${badge.className}`}
                                            >
                                                {badge.label}
                                            </span>
                                            <span className="text-[11px] text-zinc-500">
                                                {formatTime(conv.last_message_at ?? conv.updated_at)}
                                            </span>
                                        </div>
                                    </div>

                                    <p className="truncate text-xs text-zinc-300">
                                        {conv.last_message_body
                                            ? `${conv.last_message_sender_display_name ?? ''}: ${conv.last_message_body}`
                                            : 'Conversation opened — send the first message.'}
                                    </p>
                                </Link>
                            </li>
                        );
                    })}
                </ul>
            )}
        </AppShell>
    );
}
