import { Link, router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, useEffect, useRef, useState } from 'react';

import { AppShell } from '@/layouts/AppShell';
import { getEcho } from '@/lib/echo';
import type {
    ConversationClosedPayload,
    ConversationDetail,
    ConversationStatus,
    MessageItem,
    MessageSentPayload,
    SharedProps,
} from '@/types/mpoko';

interface Props {
    conversation: ConversationDetail;
    messages: MessageItem[];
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

function formatTime(iso: string): string {
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) {
        return '';
    }

    return date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });
}

export default function ConversationsShow({ conversation: initialConversation, messages: initialMessages }: Props) {
    const { props } = usePage<SharedProps>();
    const currentUser = props.auth.user;

    const [conversation, setConversation] = useState<ConversationDetail>(initialConversation);
    const [messages, setMessages] = useState<MessageItem[]>(initialMessages);
    const [confirmingClose, setConfirmingClose] = useState(false);
    const [closing, setClosing] = useState(false);
    const bottomRef = useRef<HTMLDivElement | null>(null);

    const messageForm = useForm<{ body: string }>({ body: '' });

    useEffect(() => {
        setConversation(initialConversation);
    }, [initialConversation]);

    useEffect(() => {
        setMessages(initialMessages);
    }, [initialMessages]);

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
        });

        return () => {
            channel.stopListening('MessageSent');
            channel.stopListening('ConversationClosed');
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

    const badge = statusBadge[conversation.status];
    const isOpen = conversation.status === 'open';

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
                                onClick={() => setConfirmingClose(true)}
                                className="rounded-lg border border-zinc-700 bg-zinc-950 px-2.5 py-1 text-xs font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white"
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

                {confirmingClose && isOpen && (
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

            {/* Timeline container structured to hold text messages and future inline Link-Up cards */}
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
