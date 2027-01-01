import { Link, router, useForm, usePage } from '@inertiajs/react';
import { type FormEvent, type KeyboardEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { LinkUpNavigationMap } from '@/components/LinkUpNavigationMap';
import { LocationPermissionModal } from '@/components/LocationPermissionModal';
import { SafetyActions } from '@/components/SafetyActions';
import { ServiceBundleDisplay } from '@/components/ServiceBundleDisplay';
import { ServiceBundlePicker } from '@/components/ServiceBundlePicker';
import { getEcho, readXsrfToken } from '@/lib/echo';
import { formatKes } from '@/lib/format';
import {
    describeGeolocationError,
    type GeolocationErrorInfo,
    type LocationPermissionReason,
    useLocationPermission,
} from '@/lib/geolocation';
import type {
    ConversationClosedPayload,
    ConversationDetail,
    ConversationStatus,
    LinkUpItem,
    LinkUpLocationSnapshot,
    LinkUpLocationStoppedPayload,
    LinkUpLocationUpdatedPayload,
    LinkUpServiceOption,
    LinkUpStatus,
    LinkUpUpdatedPayload,
    MessageItem,
    MessageSentPayload,
    ServiceBundle,
    SharedProps,
    WorkerAvailability,
} from '@/types/mpoko';

interface Props {
    conversation: ConversationDetail;
    messages: MessageItem[];
    activeOrLatestLinkUp: LinkUpItem | null;
    unratedCompletedLinkUp?: LinkUpItem | null;
    activeLinkUpLocation?: LinkUpLocationSnapshot | null;
    linkUps: LinkUpItem[];
    services: LinkUpServiceOption[];
    hasActiveLinkUp: boolean;
    graceClosesAt: string | null;
}

type LocationErrorState = GeolocationErrorInfo | null;

const GROUP_WINDOW_MS = 5 * 60 * 1000;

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

function isLocationShareableStatus(status: LinkUpStatus | undefined): boolean {
    return status === 'confirmed' || status === 'en_route';
}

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

function getDayKey(iso: string): string {
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) {
        return '';
    }
    return `${date.getFullYear()}-${date.getMonth()}-${date.getDate()}`;
}

function formatDayDivider(iso: string): string {
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) {
        return '';
    }

    const now = new Date();
    if (
        date.getFullYear() === now.getFullYear() &&
        date.getMonth() === now.getMonth() &&
        date.getDate() === now.getDate()
    ) {
        return 'Today';
    }

    const yesterday = new Date(now);
    yesterday.setDate(now.getDate() - 1);
    if (
        date.getFullYear() === yesterday.getFullYear() &&
        date.getMonth() === yesterday.getMonth() &&
        date.getDate() === yesterday.getDate()
    ) {
        return 'Yesterday';
    }

    return date.toLocaleDateString([], {
        weekday: 'short',
        month: 'short',
        day: 'numeric',
    });
}

function isSameMessageGroup(a: MessageItem, b: MessageItem): boolean {
    if (a.sender_id !== b.sender_id) {
        return false;
    }
    if (getDayKey(a.created_at) !== getDayKey(b.created_at)) {
        return false;
    }
    const aMs = new Date(a.created_at).getTime();
    const bMs = new Date(b.created_at).getTime();
    if (Number.isNaN(aMs) || Number.isNaN(bMs)) {
        return false;
    }
    return Math.abs(bMs - aMs) <= GROUP_WINDOW_MS;
}

function getBubbleRadiusClass(isMine: boolean, isFirstInGroup: boolean, isLastInGroup: boolean): string {
    if (isMine) {
        if (isFirstInGroup && isLastInGroup) {
            return 'rounded-2xl rounded-br-sm';
        }
        if (isFirstInGroup) {
            return 'rounded-2xl rounded-br-md';
        }
        if (isLastInGroup) {
            return 'rounded-2xl rounded-tr-md rounded-br-sm';
        }
        return 'rounded-2xl rounded-r-md';
    }

    if (isFirstInGroup && isLastInGroup) {
        return 'rounded-2xl rounded-bl-sm';
    }
    if (isFirstInGroup) {
        return 'rounded-2xl rounded-bl-md';
    }
    if (isLastInGroup) {
        return 'rounded-2xl rounded-tl-md rounded-bl-sm';
    }
    return 'rounded-2xl rounded-l-md';
}

interface ProposalDraft {
    serviceIds: number[];
    listedTotal: number;
    unavailableServiceNames: string[];
}

function resolveProposalDraft(
    services: LinkUpServiceOption[],
    pokeBundle: ServiceBundle | null,
    linkUp: LinkUpItem | null,
): ProposalDraft {
    const activeById = new Map<number, LinkUpServiceOption>(services.map((svc) => [svc.id, svc]));
    const sourceBundle = linkUp?.service_bundle ?? pokeBundle;

    const selectedSet = new Set<number>();
    if (sourceBundle) {
        for (const item of sourceBundle.items) {
            if (activeById.has(item.service_id)) {
                selectedSet.add(item.service_id);
            }
        }
    }

    const serviceIds = services.filter((svc) => selectedSet.has(svc.id)).map((svc) => svc.id);
    const listedTotal = serviceIds.reduce((sum, id) => sum + (activeById.get(id)?.listed_rate_kes ?? 0), 0);

    const unavailableById = new Map<number, string>();
    for (const bundle of [sourceBundle, pokeBundle]) {
        if (!bundle) {
            continue;
        }
        for (const item of bundle.items) {
            if (!activeById.has(item.service_id) && !unavailableById.has(item.service_id)) {
                unavailableById.set(item.service_id, item.service_name);
            }
        }
    }

    return {
        serviceIds,
        listedTotal,
        unavailableServiceNames: Array.from(unavailableById.values()),
    };
}

function selectActiveOrLatestLinkUp(items: LinkUpItem[]): {
    activeOrLatest: LinkUpItem | null;
    hasActive: boolean;
} {
    const active = items.find((entry) => isActiveStatus(entry.status)) ?? null;
    if (active) {
        return { activeOrLatest: active, hasActive: true };
    }

    const proposed = items.find((entry) => entry.status === 'proposed') ?? null;
    if (proposed) {
        return { activeOrLatest: proposed, hasActive: false };
    }

    return { activeOrLatest: items[0] ?? null, hasActive: false };
}

function mergeLinkUpUpdate(
    currentLinkUps: LinkUpItem[],
    payload: LinkUpUpdatedPayload,
    isBlocked: boolean,
): {
    linkUps: LinkUpItem[];
    activeOrLatest: LinkUpItem | null;
    hasActive: boolean;
    updatedItem: LinkUpItem;
} {
    const { worker_availability: _workerAvailability, conversation_grace_closes_at: _nextGrace, ...item } = payload;

    const existing = currentLinkUps.find((entry) => entry.id === item.id);
    const preservedMyRating = existing ? existing.my_rating : null;
    const myRating = item.status === 'completed' ? preservedMyRating : null;
    const updatedItem: LinkUpItem = {
        ...item,
        my_rating: myRating,
        can_rate: !isBlocked && item.status === 'completed' && myRating === null,
    };

    const nextLinkUps = existing
        ? currentLinkUps.map((entry) => (entry.id === item.id ? updatedItem : entry))
        : [...currentLinkUps, updatedItem];

    nextLinkUps.sort((a, b) => b.id - a.id);

    const { activeOrLatest, hasActive } = selectActiveOrLatestLinkUp(nextLinkUps);

    return {
        linkUps: nextLinkUps,
        activeOrLatest,
        hasActive,
        updatedItem,
    };
}

export default function ConversationsShow({
    conversation: initialConversation,
    messages: initialMessages,
    activeLinkUpLocation: initialActiveLinkUpLocation,
    linkUps: initialLinkUps,
    services,
    graceClosesAt: initialGraceClosesAt,
}: Props) {
    const page = usePage<SharedProps & { errors?: Record<string, string> }>();
    const currentUser = page.props.auth.user;
    const pageErrors = page.props.errors ?? {};

    const [conversation, setConversation] = useState<ConversationDetail>(initialConversation);
    const [messages, setMessages] = useState<MessageItem[]>(initialMessages);
    const [linkUps, setLinkUps] = useState<LinkUpItem[]>(initialLinkUps);
    const [activeLocation, setActiveLocation] = useState<LinkUpLocationSnapshot | null>(
        initialActiveLinkUpLocation ?? null,
    );
    const [graceClosesAt, setGraceClosesAt] = useState<string | null>(
        initialGraceClosesAt ?? initialConversation.grace_closes_at,
    );
    const [confirmingClose, setConfirmingClose] = useState(false);
    const [closing, setClosing] = useState(false);
    const [showProposeForm, setShowProposeForm] = useState(false);
    const [linkUpCollapsed, setLinkUpCollapsed] = useState(false);
    const [linkUpActionBusy, setLinkUpActionBusy] = useState<string | null>(null);
    const [workerAvailability, setWorkerAvailability] = useState<WorkerAvailability | null>(
        page.props.worker_availability ?? null,
    );
    const [goingOnline, setGoingOnline] = useState<'locating' | 'updating' | null>(null);
    const [goOnlineError, setGoOnlineError] = useState<string | null>(null);
    const [isWatchingLive, setIsWatchingLive] = useState(false);
    const [locationBusy, setLocationBusy] = useState<'live' | 'pin' | 'stop' | null>(null);
    const [locationError, setLocationError] = useState<LocationErrorState>(null);
    const [pendingLocationReason, setPendingLocationReason] = useState<LocationPermissionReason | null>(null);
    const { markGranted, markDenied, checkPermissionNow } = useLocationPermission();
    const [lastLocationSentAt, setLastLocationSentAt] = useState<string | null>(null);
    const [showManualPinForm, setShowManualPinForm] = useState(false);
    const [manualPinLat, setManualPinLat] = useState('');
    const [manualPinLng, setManualPinLng] = useState('');
    const bottomRef = useRef<HTMLDivElement | null>(null);
    const textareaRef = useRef<HTMLTextAreaElement | null>(null);
    const hasMountedMessagesRef = useRef(false);
    const watchIdRef = useRef<number | null>(null);
    const lastSentMsRef = useRef<number>(0);
    const linkUpsRef = useRef<LinkUpItem[]>(initialLinkUps);
    const conversationStatusRef = useRef<ConversationStatus>(initialConversation.status);

    const { activeOrLatest: linkUp, hasActive: hasActiveLinkUp } = useMemo(
        () => selectActiveOrLatestLinkUp(linkUps),
        [linkUps],
    );

    const updateLinkUps = useCallback((updater: (current: LinkUpItem[]) => LinkUpItem[]) => {
        const next = updater(linkUpsRef.current);
        linkUpsRef.current = next;
        setLinkUps(next);
        return next;
    }, []);

    const isCurrentUserWorker = currentUser?.id === conversation.worker_id;
    const isCurrentUserWorkerRef = useRef<boolean>(isCurrentUserWorker);
    isCurrentUserWorkerRef.current = isCurrentUserWorker;

    const clearLiveWatch = useCallback(() => {
        if (watchIdRef.current !== null && typeof navigator !== 'undefined' && 'geolocation' in navigator) {
            navigator.geolocation.clearWatch(watchIdRef.current);
            watchIdRef.current = null;
        }
        setIsWatchingLive(false);
    }, []);

    const proposalDraft = useMemo(
        () => resolveProposalDraft(services, conversation.poke.service_bundle, linkUp),
        [services, conversation.poke.service_bundle, linkUp],
    );
    const [selectedServiceIds, setSelectedServiceIds] = useState<number[]>(() => proposalDraft.serviceIds);
    const [rateManuallyEdited, setRateManuallyEdited] = useState(false);

    const messageForm = useForm<{ body: string }>({ body: '' });
    const proposeForm = useForm<{
        service_ids: number[];
        agreed_rate_kes: string;
        meeting_note: string;
    }>({
        service_ids: proposalDraft.serviceIds,
        agreed_rate_kes: proposalDraft.listedTotal > 0 ? String(proposalDraft.listedTotal) : '',
        meeting_note: '',
    });
    const setProposeData = proposeForm.setData;
    const proposeFormErrors = proposeForm.errors as Partial<
        Record<'service_ids' | 'agreed_rate_kes' | 'meeting_note', string>
    >;
    const ratingForm = useForm<{ score: number; comment: string }>({
        score: 0,
        comment: '',
    });
    const ratingFormErrors = ratingForm.errors as Partial<Record<'score' | 'comment' | 'rating', string>>;

    useEffect(() => {
        conversationStatusRef.current = initialConversation.status;
        setConversation(initialConversation);
    }, [initialConversation]);

    useEffect(() => {
        conversationStatusRef.current = conversation.status;
    }, [conversation.status]);

    useEffect(() => {
        setMessages(initialMessages);
    }, [initialMessages]);

    useEffect(() => {
        linkUpsRef.current = initialLinkUps;
        setLinkUps(initialLinkUps);
    }, [initialLinkUps]);

    useEffect(() => {
        const survivingServices = services.filter((svc) => selectedServiceIds.includes(svc.id));
        const survivingIds = survivingServices.map((svc) => svc.id);
        const nextListedTotal = survivingServices.reduce((sum, svc) => sum + svc.listed_rate_kes, 0);
        const nextAgreedRate = nextListedTotal > 0 ? String(nextListedTotal) : '';

        if (
            selectedServiceIds.length !== survivingIds.length ||
            selectedServiceIds.some((id, index) => id !== survivingIds[index])
        ) {
            setSelectedServiceIds(survivingIds);
        }

        setProposeData((prev) => {
            const idsUnchanged =
                prev.service_ids.length === survivingIds.length &&
                prev.service_ids.every((id, index) => id === survivingIds[index]);
            const targetRate = rateManuallyEdited ? prev.agreed_rate_kes : nextAgreedRate;
            if (idsUnchanged && prev.agreed_rate_kes === targetRate) {
                return prev;
            }

            return {
                ...prev,
                service_ids: survivingIds,
                agreed_rate_kes: targetRate,
            };
        });
    }, [services, selectedServiceIds, rateManuallyEdited, setProposeData]);

    useEffect(() => {
        setActiveLocation(initialActiveLinkUpLocation ?? null);
    }, [initialActiveLinkUpLocation]);

    useEffect(() => {
        return () => {
            clearLiveWatch();
        };
    }, [clearLiveWatch]);

    useEffect(() => {
        if (!linkUp || !isLocationShareableStatus(linkUp.status) || !linkUp.location_sharing_active) {
            setActiveLocation(null);
            if (!linkUp || !isLocationShareableStatus(linkUp.status)) {
                clearLiveWatch();
            }
        }
    }, [linkUp, clearLiveWatch]);

    useEffect(() => {
        setGraceClosesAt(initialGraceClosesAt ?? initialConversation.grace_closes_at);
    }, [initialGraceClosesAt, initialConversation]);

    useEffect(() => {
        setWorkerAvailability(page.props.worker_availability ?? null);
    }, [page.props.worker_availability]);

    useEffect(() => {
        const behavior: ScrollBehavior = hasMountedMessagesRef.current ? 'smooth' : 'auto';
        hasMountedMessagesRef.current = true;
        bottomRef.current?.scrollIntoView({ behavior });
    }, [messages.length]);

    useEffect(() => {
        const el = textareaRef.current;
        if (!el) {
            return;
        }
        el.style.height = 'auto';
        el.style.height = `${Math.min(el.scrollHeight, 120)}px`;
    }, [messageForm.data.body]);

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
            router.flushAll();
            setConversation((current) =>
                current.id === payload.conversation_id
                    ? {
                          ...current,
                          status: payload.status,
                          closed_by_id: payload.closed_by_id,
                          closed_at: payload.closed_at,
                          grace_closes_at: payload.status === 'blocked' ? null : current.grace_closes_at,
                      }
                    : current,
            );
            setConfirmingClose(false);
            setShowProposeForm(false);

            if (payload.status === 'blocked') {
                conversationStatusRef.current = 'blocked';
                clearLiveWatch();
                setActiveLocation(null);
                setLastLocationSentAt(null);
                setShowManualPinForm(false);
                setGraceClosesAt(null);
                updateLinkUps((current) =>
                    current.map((entry) => ({
                        ...entry,
                        status:
                            isActiveStatus(entry.status) || entry.status === 'proposed' ? 'cancelled' : entry.status,
                        can_rate: false,
                        location_sharing_active: false,
                        location_sharing_started_at: null,
                    })),
                );
            }
        });

        channel.listen('LinkUpUpdated', (payload: LinkUpUpdatedPayload) => {
            if (payload.conversation_id !== conversation.id) {
                return;
            }

            router.flushAll();

            const merged = mergeLinkUpUpdate(linkUpsRef.current, payload, conversationStatusRef.current === 'blocked');
            linkUpsRef.current = merged.linkUps;
            setLinkUps(merged.linkUps);
            setLinkUpCollapsed(false);

            const nextGrace = payload.conversation_grace_closes_at;
            setGraceClosesAt(nextGrace);
            setConversation((current) => ({
                ...current,
                grace_closes_at: nextGrace,
            }));

            if (isCurrentUserWorkerRef.current) {
                setWorkerAvailability(payload.worker_availability);
            }

            if (merged.hasActive) {
                setShowProposeForm(false);
                setConfirmingClose(false);
            }

            if (
                !merged.activeOrLatest ||
                !isLocationShareableStatus(merged.activeOrLatest.status) ||
                !merged.activeOrLatest.location_sharing_active
            ) {
                setActiveLocation(null);
                if (!merged.activeOrLatest || !isLocationShareableStatus(merged.activeOrLatest.status)) {
                    clearLiveWatch();
                }
            }
        });

        channel.listen('LinkUpLocationStopped', (payload: LinkUpLocationStoppedPayload) => {
            if (payload.conversation_id !== conversation.id) {
                return;
            }

            setActiveLocation(null);
            clearLiveWatch();
            setLastLocationSentAt(null);
            setShowManualPinForm(false);
            if (payload.reason === 'blocked') {
                router.flushAll();
                conversationStatusRef.current = 'blocked';
            }
            updateLinkUps((current) =>
                current.map((entry) =>
                    entry.id === payload.link_up_id
                        ? {
                              ...entry,
                              status: payload.reason === 'blocked' ? 'cancelled' : entry.status,
                              can_rate: payload.reason === 'blocked' ? false : entry.can_rate,
                              location_sharing_active: false,
                              location_sharing_started_at: null,
                          }
                        : payload.reason === 'blocked'
                          ? { ...entry, can_rate: false }
                          : entry,
                ),
            );

            if (payload.reason === 'blocked') {
                setGraceClosesAt(null);
                setConfirmingClose(false);
                setShowProposeForm(false);
                setConversation((current) => ({
                    ...current,
                    status: 'blocked',
                    grace_closes_at: null,
                }));
            }
        });

        return () => {
            channel.stopListening('MessageSent');
            channel.stopListening('ConversationClosed');
            channel.stopListening('LinkUpUpdated');
            channel.stopListening('LinkUpLocationStopped');
            echo.leave(channelName);
        };
    }, [conversation.id, clearLiveWatch, updateLinkUps]);

    const activeLinkUpId = linkUp?.id ?? null;
    const activeLinkUpStatus = linkUp?.status;
    const activeLinkUpSharing = linkUp?.location_sharing_active ?? false;
    const activeLinkUpStartedAt = linkUp?.location_sharing_started_at ?? null;

    useEffect(() => {
        if (
            !isCurrentUserWorker ||
            activeLinkUpId === null ||
            !isLocationShareableStatus(activeLinkUpStatus) ||
            !activeLinkUpSharing
        ) {
            return;
        }

        let cancelled = false;

        async function fetchLocationSnapshot() {
            try {
                const response = await fetch(`/link-ups/${activeLinkUpId}/location`, {
                    method: 'GET',
                    credentials: 'same-origin',
                    headers: {
                        Accept: 'application/json',
                    },
                });
                if (!response.ok || cancelled) {
                    return;
                }

                const snapshot = (await response.json()) as LinkUpLocationSnapshot;
                if (cancelled) {
                    return;
                }

                if (snapshot.active) {
                    setActiveLocation(snapshot);
                } else {
                    setActiveLocation(null);
                }
            } catch {
                // Keep waiting for live Echo updates if initial fetch fails.
            }
        }

        void fetchLocationSnapshot();

        const echo = getEcho();
        if (!echo) {
            return () => {
                cancelled = true;
            };
        }

        const locationChannelName = `link-ups.${activeLinkUpId}.location`;
        const locationChannel = echo.private(locationChannelName);

        locationChannel.listen('LinkUpLocationUpdated', (payload: LinkUpLocationUpdatedPayload) => {
            if (payload.link_up_id !== activeLinkUpId) {
                return;
            }

            setActiveLocation((current) => ({
                link_up_id: payload.link_up_id,
                active: true,
                location_sharing_started_at: current?.location_sharing_started_at ?? activeLinkUpStartedAt,
                live_lat: payload.live_lat,
                live_lng: payload.live_lng,
                live_updated_at: payload.live_updated_at,
                fallback_pin_lat: payload.fallback_pin_lat,
                fallback_pin_lng: payload.fallback_pin_lng,
            }));
        });

        locationChannel.listen('LinkUpLocationStopped', (payload: LinkUpLocationStoppedPayload) => {
            if (payload.link_up_id !== activeLinkUpId) {
                return;
            }

            setActiveLocation(null);
            clearLiveWatch();
            setLastLocationSentAt(null);
            setShowManualPinForm(false);
            if (payload.reason === 'blocked') {
                conversationStatusRef.current = 'blocked';
            }
            updateLinkUps((current) =>
                current.map((entry) =>
                    entry.id === payload.link_up_id
                        ? {
                              ...entry,
                              status: payload.reason === 'blocked' ? 'cancelled' : entry.status,
                              can_rate: payload.reason === 'blocked' ? false : entry.can_rate,
                              location_sharing_active: false,
                              location_sharing_started_at: null,
                          }
                        : payload.reason === 'blocked'
                          ? { ...entry, can_rate: false }
                          : entry,
                ),
            );

            if (payload.reason === 'blocked') {
                router.flushAll();
                setGraceClosesAt(null);
                setConversation((current) => ({
                    ...current,
                    status: 'blocked',
                    grace_closes_at: null,
                }));
            }
        });

        return () => {
            cancelled = true;
            locationChannel.stopListening('LinkUpLocationUpdated');
            locationChannel.stopListening('LinkUpLocationStopped');
            echo.leave(locationChannelName);
        };
    }, [
        isCurrentUserWorker,
        activeLinkUpId,
        activeLinkUpStatus,
        activeLinkUpSharing,
        activeLinkUpStartedAt,
        clearLiveWatch,
        updateLinkUps,
    ]);

    const submitMessage = () => {
        if (conversation.status !== 'open' || messageForm.processing || messageForm.data.body.trim() === '') {
            return;
        }

        messageForm.post(`/conversations/${conversation.id}/messages`, {
            preserveScroll: true,
            onSuccess: () => {
                messageForm.reset('body');
                if (textareaRef.current) {
                    textareaRef.current.style.height = 'auto';
                }
            },
        });
    };

    const handleSendMessage = (event: FormEvent) => {
        event.preventDefault();
        submitMessage();
    };

    const handleComposerKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
        if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
            event.preventDefault();
            submitMessage();
        }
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

    const selectedServices = services.filter((svc) => selectedServiceIds.includes(svc.id));
    const selectedListedTotal = selectedServices.reduce((sum, svc) => sum + svc.listed_rate_kes, 0);

    const handleToggleProposeForm = () => {
        if (showProposeForm) {
            setShowProposeForm(false);
            return;
        }

        setSelectedServiceIds(proposalDraft.serviceIds);
        setRateManuallyEdited(false);
        proposeForm.setData({
            service_ids: proposalDraft.serviceIds,
            agreed_rate_kes: proposalDraft.listedTotal > 0 ? String(proposalDraft.listedTotal) : '',
            meeting_note: '',
        });
        proposeForm.clearErrors();
        setLinkUpCollapsed(false);
        setShowProposeForm(true);
    };

    const handleToggleService = (serviceId: number) => {
        const nextSelectedIds = selectedServiceIds.includes(serviceId)
            ? selectedServiceIds.filter((id) => id !== serviceId)
            : [...selectedServiceIds, serviceId];
        const orderedNextServices = services.filter((svc) => nextSelectedIds.includes(svc.id));
        const orderedNextIds = orderedNextServices.map((svc) => svc.id);
        const nextListedTotal = orderedNextServices.reduce((sum, svc) => sum + svc.listed_rate_kes, 0);

        setSelectedServiceIds(orderedNextIds);
        proposeForm.setData((prev) => ({
            ...prev,
            service_ids: orderedNextIds,
            agreed_rate_kes: rateManuallyEdited
                ? prev.agreed_rate_kes
                : nextListedTotal > 0
                  ? String(nextListedTotal)
                  : '',
        }));
    };

    const handleAgreedRateChange = (value: string) => {
        setRateManuallyEdited(true);
        proposeForm.setData('agreed_rate_kes', value);
    };

    const handleResetAgreedRate = () => {
        setRateManuallyEdited(false);
        proposeForm.setData('agreed_rate_kes', selectedListedTotal > 0 ? String(selectedListedTotal) : '');
    };

    const handleProposeSubmit = (event: FormEvent) => {
        event.preventDefault();
        const orderedServiceIds = selectedServices.map((svc) => svc.id);
        const agreedRate = Number(proposeForm.data.agreed_rate_kes);
        if (orderedServiceIds.length === 0 || !Number.isFinite(agreedRate) || agreedRate <= 0) {
            return;
        }

        proposeForm.transform((data) => ({
            service_ids: orderedServiceIds,
            agreed_rate_kes: Number(data.agreed_rate_kes),
            meeting_note: data.meeting_note,
        }));

        proposeForm.post(`/conversations/${conversation.id}/link-ups`, {
            preserveScroll: true,
            onSuccess: () => {
                setShowProposeForm(false);
                setRateManuallyEdited(false);
                proposeForm.setData('meeting_note', '');
            },
        });
    };

    const handleSubmitRating = (event: FormEvent, targetLinkUpId: number) => {
        event.preventDefault();
        if (ratingForm.data.score < 1) {
            return;
        }

        ratingForm.post(`/link-ups/${targetLinkUpId}/ratings`, {
            preserveScroll: true,
            onSuccess: () => {
                ratingForm.reset();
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

    const sendEnjoyerLocation = useCallback(
        async (
            linkUpId: number,
            endpoint: 'location' | 'fallback-pin',
            lat: number,
            lng: number,
            background = false,
        ): Promise<boolean> => {
            try {
                const headers: Record<string, string> = {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                };
                const xsrf = readXsrfToken();
                if (xsrf) {
                    headers['X-XSRF-TOKEN'] = xsrf;
                }

                const body = endpoint === 'location' ? { lat, lng, background } : { lat, lng };
                const response = await fetch(`/link-ups/${linkUpId}/${endpoint}`, {
                    method: 'PUT',
                    credentials: 'same-origin',
                    headers,
                    body: JSON.stringify(body),
                });

                if (!response.ok) {
                    let message = 'Could not update your Link-Up location. Please try again.';
                    let errorCode: string | undefined;
                    try {
                        const errBody = (await response.json()) as {
                            error?: string;
                            message?: string;
                            errors?: Record<string, string[]>;
                        };
                        errorCode = errBody.error;
                        const firstFieldError = errBody.errors ? Object.values(errBody.errors)[0]?.[0] : undefined;
                        message = firstFieldError ?? errBody.message ?? message;
                    } catch {
                        // Keep fallback message.
                    }

                    if (response.status === 409) {
                        clearLiveWatch();
                        setLastLocationSentAt(null);
                        updateLinkUps((current) =>
                            current.map((entry) =>
                                entry.id === linkUpId
                                    ? {
                                          ...entry,
                                          location_sharing_active: false,
                                          location_sharing_started_at: null,
                                      }
                                    : entry,
                            ),
                        );

                        if (background && errorCode === 'location_sharing_not_active') {
                            return false;
                        }
                    }

                    setLocationError({ denied: false, message });
                    return false;
                }

                const payload = (await response.json()) as {
                    ok: boolean;
                    location_sharing_active?: boolean;
                    location_sharing_started_at?: string | null;
                    live_updated_at?: string | null;
                };

                setLocationError(null);
                setLastLocationSentAt(payload.live_updated_at ?? new Date().toISOString());
                updateLinkUps((current) =>
                    current.map((entry) =>
                        entry.id === linkUpId
                            ? {
                                  ...entry,
                                  location_sharing_active: payload.location_sharing_active ?? true,
                                  location_sharing_started_at:
                                      payload.location_sharing_started_at ?? entry.location_sharing_started_at,
                              }
                            : entry,
                    ),
                );

                return true;
            } catch {
                setLocationError({
                    denied: false,
                    message: 'Network error while updating your location. Check your connection and try again.',
                });
                return false;
            }
        },
        [clearLiveWatch, updateLinkUps],
    );

    const startLiveLocationSharing = () => {
        if (!linkUp || !isLocationShareableStatus(linkUp.status)) {
            return;
        }

        setLocationError(null);

        if (typeof window === 'undefined' || !('geolocation' in navigator)) {
            setLocationError({
                denied: true,
                message:
                    'Your browser does not support Geolocation. Drop a static meeting-point pin manually below instead.',
            });
            setShowManualPinForm(true);
            return;
        }

        const targetLinkUpId = linkUp.id;
        setLocationBusy('live');

        navigator.geolocation.getCurrentPosition(
            (position) => {
                markGranted();
                void (async () => {
                    const ok = await sendEnjoyerLocation(
                        targetLinkUpId,
                        'location',
                        position.coords.latitude,
                        position.coords.longitude,
                        false,
                    );
                    setLocationBusy(null);
                    if (!ok) {
                        return;
                    }

                    lastSentMsRef.current = Date.now();
                    clearLiveWatch();
                    setIsWatchingLive(true);

                    watchIdRef.current = navigator.geolocation.watchPosition(
                        (watchPos) => {
                            const nowMs = Date.now();
                            if (nowMs - lastSentMsRef.current < 5000) {
                                return;
                            }
                            lastSentMsRef.current = nowMs;
                            void sendEnjoyerLocation(
                                targetLinkUpId,
                                'location',
                                watchPos.coords.latitude,
                                watchPos.coords.longitude,
                                true,
                            );
                        },
                        (watchErr) => {
                            const described = describeGeolocationError(watchErr, 'link_up');
                            setLocationError(described);
                            if (described.denied) {
                                markDenied();
                                clearLiveWatch();
                                setShowManualPinForm(true);
                            }
                        },
                        { enableHighAccuracy: true, timeout: 15000, maximumAge: 5000 },
                    );
                })();
            },
            (error) => {
                setLocationBusy(null);
                const described = describeGeolocationError(error, 'link_up');
                setLocationError(described);
                if (described.denied) {
                    markDenied();
                    setShowManualPinForm(true);
                }
            },
            { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 },
        );
    };

    const handleShareLiveLocation = async () => {
        if (!linkUp || !isLocationShareableStatus(linkUp.status) || locationBusy !== null) {
            return;
        }

        const currentPermission = await checkPermissionNow();
        if (currentPermission === 'granted') {
            startLiveLocationSharing();
            return;
        }

        setPendingLocationReason('link_up_live');
    };

    const startDropFallbackPinFromGPS = () => {
        if (!linkUp || !isLocationShareableStatus(linkUp.status)) {
            return;
        }

        setLocationError(null);

        if (typeof window === 'undefined' || !('geolocation' in navigator)) {
            setShowManualPinForm(true);
            return;
        }

        const targetLinkUpId = linkUp.id;
        setLocationBusy('pin');

        navigator.geolocation.getCurrentPosition(
            (position) => {
                markGranted();
                void (async () => {
                    const lat = position.coords.latitude;
                    const lng = position.coords.longitude;
                    setManualPinLat(lat.toFixed(6));
                    setManualPinLng(lng.toFixed(6));
                    await sendEnjoyerLocation(targetLinkUpId, 'fallback-pin', lat, lng);
                    setLocationBusy(null);
                })();
            },
            (error) => {
                setLocationBusy(null);
                const described = describeGeolocationError(error, 'link_up');
                if (described.denied) {
                    markDenied();
                }
                setLocationError(described);
                setShowManualPinForm(true);
            },
            { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 },
        );
    };

    const handleDropFallbackPinFromGPS = async () => {
        if (!linkUp || !isLocationShareableStatus(linkUp.status) || locationBusy !== null) {
            return;
        }

        const currentPermission = await checkPermissionNow();
        if (currentPermission === 'granted') {
            startDropFallbackPinFromGPS();
            return;
        }

        setPendingLocationReason('link_up_pin');
    };

    const startGoOnline = () => {
        setGoOnlineError(null);

        if (typeof window === 'undefined' || !('geolocation' in navigator)) {
            setGoOnlineError('Your browser does not support Geolocation, which is required to go Online.');
            return;
        }

        setGoingOnline('locating');
        navigator.geolocation.getCurrentPosition(
            (position) => {
                markGranted();
                setGoingOnline('updating');
                router.put(
                    '/worker/availability',
                    {
                        availability: 'online',
                        lat: position.coords.latitude,
                        lng: position.coords.longitude,
                    },
                    {
                        preserveScroll: true,
                        onFinish: () => setGoingOnline(null),
                    },
                );
            },
            (error) => {
                setGoingOnline(null);
                const described = describeGeolocationError(error, 'worker_online');
                if (described.denied) {
                    markDenied();
                }
                setGoOnlineError(described.message);
            },
            { enableHighAccuracy: true, timeout: 15000, maximumAge: 0 },
        );
    };

    const handleGoOnline = async () => {
        if (goingOnline !== null) {
            return;
        }

        const currentPermission = await checkPermissionNow();
        if (currentPermission === 'granted') {
            startGoOnline();
            return;
        }

        setPendingLocationReason('worker_online');
    };

    const handleConfirmLinkUpLocationModal = () => {
        const reason = pendingLocationReason;
        setPendingLocationReason(null);
        if (reason === 'link_up_live') {
            startLiveLocationSharing();
        } else if (reason === 'link_up_pin') {
            startDropFallbackPinFromGPS();
        } else if (reason === 'worker_online') {
            startGoOnline();
        }
    };

    const handleManualFallbackPinSubmit = async (event: FormEvent) => {
        event.preventDefault();
        if (!linkUp || !isLocationShareableStatus(linkUp.status)) {
            return;
        }

        const lat = Number(manualPinLat);
        const lng = Number(manualPinLng);
        if (!Number.isFinite(lat) || lat < -90 || lat > 90 || !Number.isFinite(lng) || lng < -180 || lng > 180) {
            setLocationError({
                denied: false,
                message: 'Enter a valid latitude (-90 to 90) and longitude (-180 to 180).',
            });
            return;
        }

        setLocationBusy('pin');
        const ok = await sendEnjoyerLocation(linkUp.id, 'fallback-pin', lat, lng);
        setLocationBusy(null);
        if (ok) {
            setShowManualPinForm(false);
        }
    };

    const handleStopLocationSharing = async () => {
        if (!linkUp || !isLocationShareableStatus(linkUp.status)) {
            return;
        }

        clearLiveWatch();
        setLocationBusy('stop');
        setLocationError(null);

        try {
            const headers: Record<string, string> = {
                Accept: 'application/json',
            };
            const xsrf = readXsrfToken();
            if (xsrf) {
                headers['X-XSRF-TOKEN'] = xsrf;
            }

            const response = await fetch(`/link-ups/${linkUp.id}/location`, {
                method: 'DELETE',
                credentials: 'same-origin',
                headers,
            });

            if (response.ok) {
                setLastLocationSentAt(null);
                updateLinkUps((current) =>
                    current.map((entry) =>
                        entry.id === linkUp.id
                            ? {
                                  ...entry,
                                  location_sharing_active: false,
                                  location_sharing_started_at: null,
                              }
                            : entry,
                    ),
                );
            } else {
                setLocationError({
                    denied: false,
                    message: 'Could not stop location sharing right now. Please try again.',
                });
            }
        } catch {
            setLocationError({
                denied: false,
                message: 'Network error while stopping location sharing. Please try again.',
            });
        } finally {
            setLocationBusy(null);
        }
    };

    const badge = statusBadge[conversation.status];
    const isOpen = conversation.status === 'open';
    const isBlocked = conversation.status === 'blocked';
    const canProposeLinkUp = isOpen && !hasActiveLinkUp;
    const isProposer = linkUp !== null && currentUser?.id === linkUp.proposer_id;
    const formattedGraceClosesAt = formatDateTime(graceClosesAt);
    const canShareOrViewLocation = isOpen && linkUp !== null && isLocationShareableStatus(linkUp.status);
    const hasWorkerCoordinates =
        activeLocation !== null &&
        activeLocation.active &&
        ((activeLocation.live_lat !== null && activeLocation.live_lng !== null) ||
            (activeLocation.fallback_pin_lat !== null && activeLocation.fallback_pin_lng !== null));
    const hasEnjoyerLocation = Boolean(linkUp?.location_sharing_active) || hasWorkerCoordinates;
    const linkUpActionKey = linkUp
        ? `${linkUp.id}:${linkUp.status}:${linkUp.location_sharing_active ? 'loc' : 'noloc'}`
        : 'none';
    const prevLinkUpActionKeyRef = useRef<string>(linkUpActionKey);

    useEffect(() => {
        if (prevLinkUpActionKeyRef.current !== linkUpActionKey) {
            prevLinkUpActionKeyRef.current = linkUpActionKey;
            setLinkUpCollapsed(false);
        }
    }, [linkUpActionKey]);
    const ratingTarget = useMemo(() => {
        if (isBlocked) {
            return null;
        }
        if (linkUp !== null && linkUp.status === 'completed' && linkUp.my_rating === null && linkUp.can_rate) {
            return linkUp;
        }
        return (
            linkUps.find((entry) => entry.status === 'completed' && entry.my_rating === null && entry.can_rate) ?? null
        );
    }, [isBlocked, linkUp, linkUps]);

    const previousLinkUps = linkUps.filter((item) => item.id !== linkUp?.id);
    const parsedAgreedRate = Number(proposeForm.data.agreed_rate_kes);
    const showResetRateButton =
        selectedListedTotal > 0 &&
        (rateManuallyEdited || !Number.isFinite(parsedAgreedRate) || parsedAgreedRate !== selectedListedTotal);

    const hasLinkUpDrawerContent =
        linkUp !== null || showProposeForm || ratingTarget !== null || previousLinkUps.length > 0;
    const showLinkUpDrawerBody = hasLinkUpDrawerContent && (!linkUpCollapsed || showProposeForm);
    const isCounterpartWorker = conversation.counterpart.role === 'sex_worker';
    const counterpartInitials = getInitials(conversation.counterpart.display_name);

    const renderRatingPrompt = (target: LinkUpItem, heading: string) => (
        <form
            onSubmit={(event) => handleSubmitRating(event, target.id)}
            className="space-y-2.5 rounded-xl border border-amber-500/30 bg-zinc-900/90 p-3"
        >
            <div>
                <h3 className="text-xs font-semibold tracking-wide text-amber-200 uppercase">{heading}</h3>
                <p className="mt-0.5 text-xs text-zinc-400">
                    Share a Rating for {conversation.counterpart.display_name} after your completed Link-Up.
                </p>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 rounded-lg border border-zinc-800/80 bg-zinc-950/70 px-2.5 py-2 text-xs">
                <ServiceBundleDisplay bundle={target.service_bundle} variant="compact" className="text-zinc-200" />
                <span className="shrink-0 font-semibold text-rose-300">Agreed {formatKes(target.agreed_rate_kes)}</span>
            </div>

            {(ratingFormErrors.rating || pageErrors.rating) && (
                <div
                    role="alert"
                    className="rounded-lg border border-rose-500/30 bg-rose-500/10 p-2 text-xs text-rose-200"
                >
                    {ratingFormErrors.rating ?? pageErrors.rating}
                </div>
            )}

            <div className="space-y-1">
                <div className="flex items-center gap-2" role="group" aria-label="Select Rating">
                    {[1, 2, 3, 4, 5].map((value) => {
                        const selected = ratingForm.data.score >= value;
                        return (
                            <button
                                key={value}
                                type="button"
                                aria-label={`Rate ${value} out of 5`}
                                aria-pressed={ratingForm.data.score === value}
                                onClick={() => ratingForm.setData('score', value)}
                                className={`flex h-9 w-11 items-center justify-center gap-1 rounded-lg border text-xs font-semibold transition ${
                                    selected
                                        ? 'border-amber-400 bg-amber-400/20 text-amber-200'
                                        : 'border-zinc-700 bg-zinc-950 text-zinc-400 hover:border-zinc-600 hover:text-zinc-200'
                                }`}
                            >
                                <span aria-hidden="true">&#9733;</span>
                                <span>{value}</span>
                            </button>
                        );
                    })}
                </div>
                {ratingFormErrors.score && <p className="text-xs text-rose-300">{ratingFormErrors.score}</p>}
            </div>

            <div className="space-y-1">
                <div className="flex items-center justify-between">
                    <label htmlFor="rating-comment" className="text-xs font-medium text-zinc-300">
                        Comment (optional)
                    </label>
                    <span className="text-[11px] text-zinc-500">{ratingForm.data.comment.length}/500</span>
                </div>
                <textarea
                    id="rating-comment"
                    rows={2}
                    maxLength={500}
                    value={ratingForm.data.comment}
                    onChange={(e) => ratingForm.setData('comment', e.target.value)}
                    placeholder="Share a brief note about your Link-Up experience..."
                    className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100 placeholder:text-zinc-500 focus:border-amber-400 focus:outline-none"
                />
                {ratingFormErrors.comment && <p className="text-xs text-rose-300">{ratingFormErrors.comment}</p>}
            </div>

            <div className="flex justify-end">
                <button
                    type="submit"
                    disabled={ratingForm.processing || ratingForm.data.score < 1}
                    className="rounded-lg bg-amber-400 px-4 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-amber-300 disabled:cursor-not-allowed disabled:opacity-50"
                >
                    {ratingForm.processing ? 'Submitting...' : 'Submit Rating'}
                </button>
            </div>
        </form>
    );

    return (
        <div className="flex min-h-0 flex-1 flex-col bg-zinc-950">
            {/* Pinned Chat Header */}
            <header className="shrink-0 border-b border-zinc-800/80 bg-zinc-950/95 px-3 py-2.5 backdrop-blur">
                <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2.5">
                        <Link
                            href="/conversations"
                            prefetch="mount"
                            cacheFor={['10s', '30s']}
                            aria-label="Back to Conversations"
                            className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-full text-zinc-300 transition hover:bg-zinc-900 hover:text-white"
                        >
                            <svg
                                viewBox="0 0 20 20"
                                fill="none"
                                aria-hidden="true"
                                className="h-5 w-5"
                                stroke="currentColor"
                                strokeWidth={2}
                            >
                                <path strokeLinecap="round" strokeLinejoin="round" d="M12.5 4.5 7 10l5.5 5.5" />
                            </svg>
                        </Link>

                        <div className="relative shrink-0">
                            <div
                                className={`flex h-9 w-9 items-center justify-center rounded-full border text-xs font-semibold tracking-wide ${
                                    isBlocked
                                        ? 'border-rose-500/30 bg-rose-500/10 text-rose-200'
                                        : isCounterpartWorker
                                          ? 'border-rose-500/35 bg-gradient-to-br from-rose-500/20 to-zinc-900 text-rose-100'
                                          : 'border-zinc-700/80 bg-gradient-to-br from-zinc-800 to-zinc-900 text-zinc-100'
                                }`}
                            >
                                {counterpartInitials}
                            </div>
                            {isOpen && (
                                <span
                                    aria-hidden="true"
                                    className="absolute right-0 bottom-0 h-2.5 w-2.5 rounded-full border-2 border-zinc-950 bg-emerald-400"
                                />
                            )}
                        </div>

                        <div className="min-w-0">
                            <div className="flex items-center gap-1.5">
                                <h1 className="truncate text-sm font-semibold text-white">
                                    {conversation.counterpart.display_name}
                                </h1>
                                {!isOpen && (
                                    <span
                                        className={`shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-medium ${badge.className}`}
                                    >
                                        {badge.label}
                                    </span>
                                )}
                            </div>
                            <p className="truncate text-[11px] text-zinc-400">
                                {isCounterpartWorker ? 'Sex Worker' : 'Sex Enjoyer'}
                                {isOpen && <span className="text-emerald-400"> · Open</span>}
                            </p>
                        </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-1.5">
                        <SafetyActions
                            targetUserId={conversation.counterpart.id}
                            targetDisplayName={conversation.counterpart.display_name}
                            conversationId={conversation.id}
                            linkUpId={linkUp?.id ?? null}
                            compact
                            hideBlock={isBlocked}
                        />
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
                                className="rounded-lg border border-zinc-700 bg-zinc-950 px-2.5 py-1 text-[11px] font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white disabled:cursor-not-allowed disabled:opacity-40"
                            >
                                Close
                            </button>
                        )}
                    </div>
                </div>

                {pageErrors.conversation && (
                    <div
                        role="alert"
                        className="mt-2.5 rounded-xl border border-rose-500/30 bg-rose-500/10 p-2.5 text-xs text-rose-200"
                    >
                        {pageErrors.conversation}
                    </div>
                )}

                {pageErrors.link_up && (
                    <div
                        role="alert"
                        className="mt-2.5 rounded-xl border border-rose-500/30 bg-rose-500/10 p-2.5 text-xs text-rose-200"
                    >
                        {pageErrors.link_up}
                    </div>
                )}

                {confirmingClose && isOpen && !hasActiveLinkUp && (
                    <div className="mt-2.5 space-y-2 rounded-xl border border-rose-500/30 bg-rose-500/10 p-3">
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
            </header>

            {/* Pinned Link-Up Action Bar / Collapsible Sheet */}
            <section aria-label="Link-Up" className="shrink-0 border-b border-zinc-800/80 bg-zinc-900/75 backdrop-blur">
                <div className="flex items-center justify-between gap-2 px-3.5 py-2">
                    <div className="flex min-w-0 items-center gap-2">
                        <span
                            aria-hidden="true"
                            className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-rose-500/15 text-rose-300"
                        >
                            <svg
                                viewBox="0 0 20 20"
                                fill="none"
                                className="h-3.5 w-3.5"
                                stroke="currentColor"
                                strokeWidth={1.8}
                            >
                                <path
                                    strokeLinecap="round"
                                    strokeLinejoin="round"
                                    d="M7.5 10.5 9.5 12.5 13 8M10 17.5a7.5 7.5 0 1 0 0-15 7.5 7.5 0 0 0 0 15Z"
                                />
                            </svg>
                        </span>
                        {linkUp ? (
                            <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                                <span className="text-xs font-semibold text-zinc-100">Link-Up</span>
                                <span
                                    className={`rounded-full border px-2 py-0.5 text-[10px] font-medium ${linkUpStatusBadge[linkUp.status].className}`}
                                >
                                    {linkUpStatusBadge[linkUp.status].label}
                                </span>
                                <span className="text-xs font-semibold text-rose-300">
                                    {formatKes(linkUp.agreed_rate_kes)}
                                </span>
                            </div>
                        ) : (
                            <div className="min-w-0">
                                <p className="truncate text-xs font-medium text-zinc-200">
                                    Link-Up{' '}
                                    <span className="font-normal text-zinc-400">
                                        · Agree on Services &amp; KES Rate
                                    </span>
                                </p>
                            </div>
                        )}
                    </div>

                    <div className="flex shrink-0 items-center gap-1.5">
                        {canProposeLinkUp && (
                            <button
                                type="button"
                                onClick={handleToggleProposeForm}
                                className="rounded-full border border-rose-500/40 bg-rose-500/15 px-3 py-1 text-xs font-semibold text-rose-100 transition hover:bg-rose-500/25"
                            >
                                {showProposeForm
                                    ? 'Hide Form'
                                    : linkUp?.status === 'proposed'
                                      ? 'Counter-Propose'
                                      : linkUps.length > 0
                                        ? 'Propose Another Link-Up'
                                        : 'Propose a Link-Up'}
                            </button>
                        )}
                        {hasLinkUpDrawerContent && !showProposeForm && (
                            <button
                                type="button"
                                aria-expanded={!linkUpCollapsed}
                                onClick={() => setLinkUpCollapsed((collapsed) => !collapsed)}
                                className="inline-flex items-center gap-1 rounded-full border border-zinc-700/80 bg-zinc-950 px-2.5 py-1 text-[11px] font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white"
                            >
                                <span>{linkUpCollapsed ? 'Details' : 'Hide'}</span>
                                <svg
                                    viewBox="0 0 16 16"
                                    fill="none"
                                    aria-hidden="true"
                                    className={`h-3 w-3 transition-transform ${linkUpCollapsed ? '' : 'rotate-180'}`}
                                    stroke="currentColor"
                                    strokeWidth={1.8}
                                >
                                    <path strokeLinecap="round" strokeLinejoin="round" d="m4 6 4 4 4-4" />
                                </svg>
                            </button>
                        )}
                    </div>
                </div>

                {showLinkUpDrawerBody && (
                    <div className="max-h-[68dvh] space-y-2.5 overflow-y-auto border-t border-zinc-800/70 px-3 py-2.5">
                        {showProposeForm && canProposeLinkUp && (
                            <form
                                onSubmit={handleProposeSubmit}
                                className="space-y-3 rounded-xl border border-zinc-800 bg-zinc-950/90 p-3.5"
                            >
                                {proposalDraft.unavailableServiceNames.length > 0 && (
                                    <div
                                        role="status"
                                        className="rounded-lg border border-amber-500/30 bg-amber-500/10 p-2.5 text-xs text-amber-100"
                                    >
                                        Unavailable{' '}
                                        {proposalDraft.unavailableServiceNames.length === 1 ? 'Service' : 'Services'}{' '}
                                        omitted:{' '}
                                        <span className="font-semibold">
                                            {proposalDraft.unavailableServiceNames.join(', ')}
                                        </span>{' '}
                                        {proposalDraft.unavailableServiceNames.length === 1 ? 'is' : 'are'} no longer
                                        active on this Sex Worker&apos;s profile and could not be pre-selected.
                                    </div>
                                )}

                                {services.length === 0 ? (
                                    <div className="space-y-3">
                                        <div
                                            role="alert"
                                            className="rounded-lg border border-rose-500/30 bg-rose-500/10 p-3 text-xs text-rose-100"
                                        >
                                            <p className="font-semibold text-rose-200">No active Services available</p>
                                            <p className="mt-1 leading-5 text-rose-100/90">
                                                This Sex Worker does not have any active Services listed right now, so a
                                                Link-Up cannot be proposed until they enable at least one Service.
                                            </p>
                                        </div>
                                        <div className="flex justify-end">
                                            <button
                                                type="button"
                                                onClick={() => setShowProposeForm(false)}
                                                className="rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-300 hover:text-white"
                                            >
                                                Close
                                            </button>
                                        </div>
                                    </div>
                                ) : (
                                    <>
                                        <div className="space-y-2">
                                            <div className="flex items-center justify-between gap-2">
                                                <span className="text-xs font-medium text-zinc-300">Services</span>
                                                <span className="text-[11px] text-zinc-400">
                                                    {selectedServices.length === 0
                                                        ? 'Select at least one Service'
                                                        : `${selectedServices.length} ${selectedServices.length === 1 ? 'Service' : 'Services'} selected`}
                                                </span>
                                            </div>

                                            <ServiceBundlePicker
                                                options={services.map((svc) => ({
                                                    id: svc.id,
                                                    name: svc.name,
                                                    rateKes: svc.listed_rate_kes,
                                                }))}
                                                selectedIds={selectedServiceIds}
                                                onToggle={handleToggleService}
                                                compact
                                            />

                                            {proposeFormErrors.service_ids && (
                                                <p role="alert" className="text-xs text-rose-300">
                                                    {proposeFormErrors.service_ids}
                                                </p>
                                            )}
                                        </div>

                                        <div
                                            aria-live="polite"
                                            className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-900/70 px-3 py-2 text-xs"
                                        >
                                            <span className="font-medium text-zinc-300">Listed total</span>
                                            <div className="flex items-center gap-2.5">
                                                <span className="font-semibold text-rose-300">
                                                    {formatKes(selectedListedTotal)}
                                                </span>
                                                {showResetRateButton && (
                                                    <button
                                                        type="button"
                                                        onClick={handleResetAgreedRate}
                                                        className="rounded-md border border-zinc-700 bg-zinc-950 px-2 py-0.5 text-[11px] font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white"
                                                    >
                                                        Reset to listed total
                                                    </button>
                                                )}
                                            </div>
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
                                                onChange={(e) => handleAgreedRateChange(e.target.value)}
                                                placeholder="e.g. 3500"
                                                className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-zinc-100 placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                                required
                                            />
                                            <p className="text-[11px] text-zinc-500">
                                                {rateManuallyEdited &&
                                                selectedListedTotal > 0 &&
                                                Number.isFinite(parsedAgreedRate) &&
                                                parsedAgreedRate !== selectedListedTotal
                                                    ? `Custom negotiated lump-sum Rate (Listed total: ${formatKes(selectedListedTotal)}).`
                                                    : 'Negotiate a single lump-sum KES Rate for the selected Service Bundle.'}
                                            </p>
                                            {proposeFormErrors.agreed_rate_kes && (
                                                <p className="text-xs text-rose-300">
                                                    {proposeFormErrors.agreed_rate_kes}
                                                </p>
                                            )}
                                        </div>

                                        <div className="space-y-1">
                                            <div className="flex items-center justify-between">
                                                <label
                                                    htmlFor="linkup-note"
                                                    className="text-xs font-medium text-zinc-300"
                                                >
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
                                            {proposeFormErrors.meeting_note && (
                                                <p className="text-xs text-rose-300">
                                                    {proposeFormErrors.meeting_note}
                                                </p>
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
                                                    selectedServices.length === 0 ||
                                                    proposeForm.data.agreed_rate_kes === '' ||
                                                    !Number.isFinite(parsedAgreedRate) ||
                                                    parsedAgreedRate <= 0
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
                                    </>
                                )}
                            </form>
                        )}

                        {linkUp && !showProposeForm && (
                            <div className="space-y-2.5 rounded-xl border border-zinc-800 bg-zinc-950/85 p-3">
                                {linkUp.status === 'proposed' && (
                                    <>
                                        <div className="space-y-1.5">
                                            <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                                                <ServiceBundleDisplay
                                                    bundle={linkUp.service_bundle}
                                                    variant="compact"
                                                    className="font-medium text-zinc-100"
                                                />
                                                <span className="shrink-0 font-semibold text-rose-300">
                                                    Agreed {formatKes(linkUp.agreed_rate_kes)}
                                                </span>
                                            </div>
                                            <p className="text-[11px] text-zinc-400">
                                                Proposed by {isProposer ? 'You' : conversation.counterpart.display_name}{' '}
                                                · Settled off-platform
                                            </p>
                                            {linkUp.meeting_note.trim() !== '' && (
                                                <div className="rounded-lg border border-zinc-800/80 bg-zinc-900/60 px-2.5 py-1.5 text-xs text-zinc-300">
                                                    <span className="text-[10px] font-medium tracking-wide text-zinc-500 uppercase">
                                                        Arrival Note:{' '}
                                                    </span>
                                                    <span className="whitespace-pre-wrap">{linkUp.meeting_note}</span>
                                                </div>
                                            )}
                                        </div>

                                        {isOpen && (
                                            <div className="flex flex-wrap items-center gap-2">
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
                                                            {linkUpActionBusy === 'confirm'
                                                                ? 'Confirming...'
                                                                : 'Confirm Link-Up'}
                                                        </button>
                                                        <button
                                                            type="button"
                                                            disabled={linkUpActionBusy !== null}
                                                            onClick={() =>
                                                                runLinkUpAction(
                                                                    'decline',
                                                                    'post',
                                                                    `/link-ups/${linkUp.id}/decline`,
                                                                )
                                                            }
                                                            className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3.5 py-2 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/20 disabled:opacity-50"
                                                        >
                                                            {linkUpActionBusy === 'decline'
                                                                ? 'Declining...'
                                                                : 'Decline'}
                                                        </button>
                                                    </>
                                                ) : (
                                                    <>
                                                        <button
                                                            type="button"
                                                            disabled={linkUpActionBusy !== null}
                                                            onClick={() =>
                                                                runLinkUpAction(
                                                                    'withdraw',
                                                                    'delete',
                                                                    `/link-ups/${linkUp.id}`,
                                                                )
                                                            }
                                                            className="rounded-lg border border-zinc-700 bg-zinc-900 px-3.5 py-2 text-xs font-semibold text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-50"
                                                        >
                                                            {linkUpActionBusy === 'withdraw'
                                                                ? 'Withdrawing...'
                                                                : 'Withdraw'}
                                                        </button>
                                                        <span className="text-[11px] text-zinc-400">
                                                            Waiting for {conversation.counterpart.display_name} to
                                                            respond.
                                                        </span>
                                                    </>
                                                )}
                                            </div>
                                        )}
                                    </>
                                )}

                                {linkUp.status === 'confirmed' && isOpen && (
                                    <div className="space-y-2">
                                        <p className="text-xs text-emerald-200/90">
                                            {isCurrentUserWorker
                                                ? 'Link-Up confirmed! You are now marked Busy and hidden from Scans.'
                                                : `Link-Up confirmed! ${conversation.counterpart.display_name} is now marked Busy and hidden from Scans.`}
                                        </p>

                                        {isCurrentUserWorker ? (
                                            <>
                                                {hasEnjoyerLocation ? (
                                                    <div className="flex flex-wrap items-center gap-2">
                                                        <button
                                                            type="button"
                                                            disabled={linkUpActionBusy !== null}
                                                            onClick={() =>
                                                                runLinkUpAction(
                                                                    'enroute',
                                                                    'post',
                                                                    `/link-ups/${linkUp.id}/en-route`,
                                                                )
                                                            }
                                                            className="rounded-lg bg-sky-500 px-3.5 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-sky-400 disabled:opacity-50"
                                                        >
                                                            {linkUpActionBusy === 'enroute'
                                                                ? 'Updating...'
                                                                : 'On My Way'}
                                                        </button>
                                                        <button
                                                            type="button"
                                                            disabled={linkUpActionBusy !== null}
                                                            onClick={() =>
                                                                runLinkUpAction(
                                                                    'cancel',
                                                                    'post',
                                                                    `/link-ups/${linkUp.id}/cancellation`,
                                                                )
                                                            }
                                                            className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/20 disabled:opacity-50"
                                                        >
                                                            {linkUpActionBusy === 'cancel'
                                                                ? 'Cancelling...'
                                                                : 'Cancel Link-Up'}
                                                        </button>
                                                    </div>
                                                ) : (
                                                    <div className="space-y-2">
                                                        <div className="rounded-lg border border-zinc-800 bg-zinc-900/60 px-2.5 py-2 text-xs text-zinc-300">
                                                            Waiting for the Sex Enjoyer to share their live location or
                                                            drop a static meeting-point pin before you head out.
                                                        </div>
                                                        <div className="flex flex-wrap items-center gap-2">
                                                            <button
                                                                type="button"
                                                                disabled={linkUpActionBusy !== null}
                                                                onClick={() =>
                                                                    runLinkUpAction(
                                                                        'cancel',
                                                                        'post',
                                                                        `/link-ups/${linkUp.id}/cancellation`,
                                                                    )
                                                                }
                                                                className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-1.5 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/20 disabled:opacity-50"
                                                            >
                                                                {linkUpActionBusy === 'cancel'
                                                                    ? 'Cancelling...'
                                                                    : 'Cancel Link-Up'}
                                                            </button>
                                                        </div>
                                                    </div>
                                                )}
                                            </>
                                        ) : null}
                                    </div>
                                )}

                                {linkUp.status === 'en_route' && isOpen && (
                                    <div className="space-y-2">
                                        <p className="text-xs text-sky-200/90">
                                            {isCurrentUserWorker
                                                ? 'You are En Route. Mark Arrived once you meet.'
                                                : 'Sex Worker is En Route. Mark Arrived once you meet.'}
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
                                                    runLinkUpAction(
                                                        'cancel',
                                                        'post',
                                                        `/link-ups/${linkUp.id}/cancellation`,
                                                    )
                                                }
                                                className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/20 disabled:opacity-50"
                                            >
                                                {linkUpActionBusy === 'cancel' ? 'Cancelling...' : 'Cancel Link-Up'}
                                            </button>
                                        </div>
                                    </div>
                                )}

                                {canShareOrViewLocation && !isCurrentUserWorker && (
                                    <div className="space-y-2 rounded-xl border border-zinc-800 bg-zinc-900/70 p-2.5">
                                        <div className="flex flex-wrap items-center justify-between gap-2">
                                            <div>
                                                <p className="text-xs font-semibold text-white">
                                                    Live Outcall Location
                                                </p>
                                                <p className="text-[11px] text-zinc-400">
                                                    {linkUp.status === 'confirmed' && !linkUp.location_sharing_active
                                                        ? 'Share your location one-way with your Sex Worker so they can head over.'
                                                        : 'Shared one-way with your Sex Worker until arrival, cancel, Block, or 2 hours.'}
                                                </p>
                                            </div>
                                            {linkUp.location_sharing_active && (
                                                <span className="rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-0.5 text-[11px] font-medium text-emerald-200">
                                                    {isWatchingLive ? 'Streaming Live' : 'Sharing Active'}
                                                </span>
                                            )}
                                        </div>

                                        {lastLocationSentAt && linkUp.location_sharing_active && (
                                            <p className="text-[11px] text-zinc-400">
                                                Last sent at {formatTime(lastLocationSentAt)}
                                            </p>
                                        )}

                                        {locationError && (
                                            <div
                                                role="alert"
                                                className="rounded-lg border border-rose-500/30 bg-rose-500/10 p-2 text-xs text-rose-200"
                                            >
                                                {locationError.message}
                                            </div>
                                        )}

                                        <div className="flex flex-wrap items-center gap-1.5">
                                            <button
                                                type="button"
                                                disabled={locationBusy !== null}
                                                onClick={() => void handleShareLiveLocation()}
                                                className="rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-zinc-950 transition hover:bg-emerald-400 disabled:opacity-50"
                                            >
                                                {locationBusy === 'live'
                                                    ? 'Acquiring GPS...'
                                                    : isWatchingLive
                                                      ? 'Refresh Live Location'
                                                      : 'Share Live Location'}
                                            </button>

                                            <button
                                                type="button"
                                                disabled={locationBusy !== null}
                                                onClick={() => void handleDropFallbackPinFromGPS()}
                                                className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-2.5 py-1.5 text-xs font-semibold text-amber-200 transition hover:bg-amber-500/20 disabled:opacity-50"
                                            >
                                                {locationBusy === 'pin'
                                                    ? 'Dropping Pin...'
                                                    : 'Drop Static Meeting-Point Pin'}
                                            </button>

                                            <button
                                                type="button"
                                                onClick={() => setShowManualPinForm((open) => !open)}
                                                className="rounded-lg border border-zinc-700 bg-zinc-950 px-2.5 py-1.5 text-xs font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white"
                                            >
                                                {showManualPinForm ? 'Hide Manual Pin' : 'Set Pin Manually'}
                                            </button>

                                            {(linkUp.location_sharing_active || isWatchingLive) && (
                                                <button
                                                    type="button"
                                                    disabled={locationBusy !== null}
                                                    onClick={() => void handleStopLocationSharing()}
                                                    className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-2.5 py-1.5 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/20 disabled:opacity-50"
                                                >
                                                    {locationBusy === 'stop' ? 'Stopping...' : 'Stop Sharing Location'}
                                                </button>
                                            )}
                                        </div>

                                        {showManualPinForm && (
                                            <form
                                                onSubmit={(e) => void handleManualFallbackPinSubmit(e)}
                                                className="grid grid-cols-1 gap-2 rounded-lg border border-zinc-800 bg-zinc-950/90 p-2.5 sm:grid-cols-2"
                                            >
                                                <div className="space-y-1">
                                                    <label
                                                        htmlFor="fallback-pin-lat"
                                                        className="text-[11px] font-medium text-zinc-300"
                                                    >
                                                        Latitude
                                                    </label>
                                                    <input
                                                        id="fallback-pin-lat"
                                                        type="number"
                                                        step="any"
                                                        min={-90}
                                                        max={90}
                                                        value={manualPinLat}
                                                        onChange={(e) => setManualPinLat(e.target.value)}
                                                        placeholder="-1.2921"
                                                        className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1.5 text-xs text-zinc-100 focus:border-amber-500 focus:outline-none"
                                                        required
                                                    />
                                                </div>
                                                <div className="space-y-1">
                                                    <label
                                                        htmlFor="fallback-pin-lng"
                                                        className="text-[11px] font-medium text-zinc-300"
                                                    >
                                                        Longitude
                                                    </label>
                                                    <input
                                                        id="fallback-pin-lng"
                                                        type="number"
                                                        step="any"
                                                        min={-180}
                                                        max={180}
                                                        value={manualPinLng}
                                                        onChange={(e) => setManualPinLng(e.target.value)}
                                                        placeholder="36.8219"
                                                        className="w-full rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1.5 text-xs text-zinc-100 focus:border-amber-500 focus:outline-none"
                                                        required
                                                    />
                                                </div>
                                                <div className="flex justify-end gap-2 sm:col-span-2">
                                                    <button
                                                        type="button"
                                                        onClick={() => setShowManualPinForm(false)}
                                                        className="rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-300 hover:text-white"
                                                    >
                                                        Cancel
                                                    </button>
                                                    <button
                                                        type="submit"
                                                        disabled={locationBusy !== null}
                                                        className="rounded-lg bg-amber-500 px-3 py-1.5 text-xs font-semibold text-zinc-950 transition hover:bg-amber-400 disabled:opacity-50"
                                                    >
                                                        {locationBusy === 'pin' ? 'Saving...' : 'Save Static Pin'}
                                                    </button>
                                                </div>
                                            </form>
                                        )}
                                    </div>
                                )}

                                {linkUp.status === 'confirmed' && isOpen && !isCurrentUserWorker && (
                                    <div className="flex flex-wrap items-center justify-between gap-2">
                                        <button
                                            type="button"
                                            disabled={linkUpActionBusy !== null}
                                            onClick={() =>
                                                runLinkUpAction('cancel', 'post', `/link-ups/${linkUp.id}/cancellation`)
                                            }
                                            className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-1.5 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/20 disabled:opacity-50"
                                        >
                                            {linkUpActionBusy === 'cancel' ? 'Cancelling...' : 'Cancel Link-Up'}
                                        </button>
                                        {linkUp.location_sharing_active && (
                                            <span className="text-[11px] text-zinc-400">
                                                Location shared · waiting for {conversation.counterpart.display_name} to
                                                head out.
                                            </span>
                                        )}
                                    </div>
                                )}

                                {canShareOrViewLocation && isCurrentUserWorker && (
                                    <>
                                        {hasWorkerCoordinates && activeLocation ? (
                                            <LinkUpNavigationMap
                                                liveLat={activeLocation.live_lat}
                                                liveLng={activeLocation.live_lng}
                                                liveUpdatedAt={activeLocation.live_updated_at}
                                                fallbackPinLat={activeLocation.fallback_pin_lat}
                                                fallbackPinLng={activeLocation.fallback_pin_lng}
                                            />
                                        ) : linkUp.status === 'en_route' ? (
                                            <div className="rounded-lg border border-zinc-800 bg-zinc-900/60 px-2.5 py-2 text-xs text-zinc-400">
                                                Waiting for the Sex Enjoyer to share their live location or drop a
                                                static meeting-point pin.
                                            </div>
                                        ) : hasEnjoyerLocation ? (
                                            <div className="rounded-lg border border-zinc-800 bg-zinc-900/60 px-2.5 py-2 text-xs text-zinc-400">
                                                Loading Sex Enjoyer location...
                                            </div>
                                        ) : null}
                                    </>
                                )}

                                {linkUp.status === 'arrived' && isOpen && (
                                    <div className="space-y-2">
                                        <p className="text-xs text-indigo-200/90">
                                            Arrival recorded. Mark Completed once the Link-Up finishes.
                                        </p>
                                        <div className="flex flex-wrap items-center gap-2">
                                            <button
                                                type="button"
                                                disabled={linkUpActionBusy !== null}
                                                onClick={() =>
                                                    runLinkUpAction(
                                                        'complete',
                                                        'post',
                                                        `/link-ups/${linkUp.id}/completion`,
                                                    )
                                                }
                                                className="rounded-lg bg-emerald-500 px-3.5 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-emerald-400 disabled:opacity-50"
                                            >
                                                {linkUpActionBusy === 'complete' ? 'Completing...' : 'Mark Completed'}
                                            </button>
                                        </div>
                                    </div>
                                )}

                                {(linkUp.status === 'completed' || linkUp.status === 'cancelled') && (
                                    <div className="space-y-1.5 rounded-lg border border-zinc-800 bg-zinc-900/70 px-2.5 py-2 text-xs text-zinc-300">
                                        <p className="font-medium text-white">
                                            {linkUp.status === 'completed' ? 'Link-Up Completed' : 'Link-Up Cancelled'}
                                        </p>
                                        {linkUp.status === 'cancelled' && linkUp.cancelled_while_en_route && (
                                            <p className="text-rose-200/90">
                                                {isCurrentUserWorker
                                                    ? 'Cancelled by the Sex Enjoyer after you were En Route.'
                                                    : 'Cancelled by you after the Sex Worker was En Route.'}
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
                                        {isCurrentUserWorker &&
                                            linkUp.status === 'completed' &&
                                            workerAvailability === 'offline' && (
                                                <div className="space-y-1.5 border-t border-zinc-800 pt-1.5">
                                                    <div className="flex flex-wrap items-center justify-between gap-2">
                                                        <p className="text-zinc-300">
                                                            You are now{' '}
                                                            <span className="font-medium text-white">Offline</span> and
                                                            hidden from Scans.
                                                        </p>
                                                        <button
                                                            type="button"
                                                            disabled={goingOnline !== null}
                                                            onClick={() => void handleGoOnline()}
                                                            className="shrink-0 rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-semibold text-zinc-950 transition hover:bg-emerald-400 disabled:opacity-60"
                                                        >
                                                            {goingOnline === 'locating'
                                                                ? 'Getting Location...'
                                                                : goingOnline === 'updating'
                                                                  ? 'Going Online...'
                                                                  : 'Go Online'}
                                                        </button>
                                                    </div>
                                                    {(goOnlineError ||
                                                        pageErrors.availability ||
                                                        pageErrors.lat ||
                                                        pageErrors.lng) && (
                                                        <p className="text-[11px] text-rose-300">
                                                            {goOnlineError ??
                                                                pageErrors.availability ??
                                                                pageErrors.lat ??
                                                                pageErrors.lng}
                                                        </p>
                                                    )}
                                                </div>
                                            )}
                                    </div>
                                )}

                                {linkUp.status === 'completed' && linkUp.my_rating !== null && (
                                    <div className="space-y-1.5 rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-2.5">
                                        <div className="flex items-center justify-between gap-2">
                                            <span className="inline-flex items-center gap-1.5 rounded-full border border-emerald-500/40 bg-emerald-500/15 px-2.5 py-0.5 text-xs font-semibold text-emerald-200">
                                                &#9733; Rating submitted ({linkUp.my_rating.score}/5)
                                            </span>
                                        </div>
                                        {linkUp.my_rating.comment.trim() !== '' && (
                                            <p className="text-xs leading-5 text-emerald-100/90">
                                                {linkUp.my_rating.comment}
                                            </p>
                                        )}
                                    </div>
                                )}

                                {ratingTarget !== null &&
                                    ratingTarget.id === linkUp.id &&
                                    renderRatingPrompt(ratingTarget, 'Rate Your Counterpart')}

                                {linkUp.status !== 'proposed' && (
                                    <details className="border-t border-zinc-800/80 pt-2">
                                        <summary className="flex cursor-pointer list-none items-center justify-between gap-2 text-[11px] text-zinc-400 hover:text-zinc-200">
                                            <span className="truncate">
                                                <ServiceBundleDisplay
                                                    bundle={linkUp.service_bundle}
                                                    variant="compact"
                                                />
                                                {linkUp.meeting_note.trim() !== '' ? ` · ${linkUp.meeting_note}` : ''}
                                            </span>
                                            <span className="shrink-0 text-[10px] font-medium text-zinc-500">
                                                Terms
                                            </span>
                                        </summary>
                                        <div className="mt-2 space-y-2">
                                            <ServiceBundleDisplay
                                                bundle={linkUp.service_bundle}
                                                className="border-zinc-800/80 bg-zinc-900/60"
                                            />
                                            <p className="text-[11px] text-zinc-400">
                                                Proposed by {isProposer ? 'You' : conversation.counterpart.display_name}{' '}
                                                · Settled off-platform
                                            </p>
                                            {linkUp.meeting_note.trim() !== '' && (
                                                <div className="rounded-lg border border-zinc-800/80 bg-zinc-900/60 p-2 text-xs text-zinc-300">
                                                    <p className="text-[10px] font-medium tracking-wide text-zinc-500 uppercase">
                                                        Arrival Note
                                                    </p>
                                                    <p className="mt-0.5 leading-5 whitespace-pre-wrap">
                                                        {linkUp.meeting_note}
                                                    </p>
                                                </div>
                                            )}
                                        </div>
                                    </details>
                                )}
                            </div>
                        )}

                        {ratingTarget !== null &&
                            ratingTarget.id !== linkUp?.id &&
                            renderRatingPrompt(ratingTarget, 'Rate Your Completed Link-Up')}

                        {previousLinkUps.length > 0 && !showProposeForm && (
                            <details className="rounded-xl border border-zinc-800/80 bg-zinc-950/60 px-3 py-2">
                                <summary className="cursor-pointer text-xs font-medium text-zinc-300 hover:text-white">
                                    Previous Link-Ups ({previousLinkUps.length})
                                </summary>
                                <ul className="mt-2.5 space-y-2">
                                    {previousLinkUps.map((past) => (
                                        <li
                                            key={past.id}
                                            className="space-y-2 rounded-lg border border-zinc-800 bg-zinc-900/60 p-2.5"
                                        >
                                            <div className="flex flex-wrap items-center justify-between gap-2">
                                                <span className="text-xs font-semibold text-rose-300">
                                                    Agreed Rate · {formatKes(past.agreed_rate_kes)}
                                                </span>
                                                <span
                                                    className={`rounded-full border px-2 py-0.5 text-[10px] font-medium ${linkUpStatusBadge[past.status].className}`}
                                                >
                                                    {linkUpStatusBadge[past.status].label}
                                                </span>
                                            </div>
                                            <ServiceBundleDisplay
                                                bundle={past.service_bundle}
                                                className="border-zinc-800/60 bg-zinc-950/70"
                                            />
                                        </li>
                                    ))}
                                </ul>
                            </details>
                        )}
                    </div>
                )}
            </section>

            {/* Scrollable Chat Message Stream */}
            <section
                aria-label="Conversation messages"
                className="min-h-0 flex-1 overflow-y-auto bg-[radial-gradient(circle_at_top,rgba(244,63,94,0.05),transparent_55%)] px-3.5 py-4"
            >
                <div className="mx-auto flex min-h-full w-full flex-col justify-end gap-3">
                    {(conversation.poke.service_bundle !== null || conversation.poke.note.trim() !== '') && (
                        <div className="mx-auto w-full max-w-sm space-y-2 rounded-2xl border border-zinc-800/80 bg-zinc-900/65 px-3.5 py-3 text-xs shadow-sm">
                            <div className="flex items-center justify-between gap-2">
                                <p className="font-medium text-zinc-300">
                                    Opened from Poke
                                    {conversation.poke.service_bundle === null ? ' · General Poke' : ''}
                                </p>
                                <span className="text-[10px] text-zinc-500">
                                    {formatTime(conversation.poke.created_at)}
                                </span>
                            </div>
                            {conversation.poke.service_bundle !== null && (
                                <ServiceBundleDisplay
                                    bundle={conversation.poke.service_bundle}
                                    className="border-zinc-800/80 bg-zinc-950/70"
                                />
                            )}
                            {conversation.poke.note.trim() !== '' && (
                                <p className="leading-5 text-zinc-300">&ldquo;{conversation.poke.note}&rdquo;</p>
                            )}
                        </div>
                    )}

                    {messages.length === 0 ? (
                        <div className="my-auto flex flex-col items-center justify-center py-8 text-center">
                            <div
                                className={`flex h-14 w-14 items-center justify-center rounded-full border text-base font-semibold ${
                                    isCounterpartWorker
                                        ? 'border-rose-500/35 bg-gradient-to-br from-rose-500/20 to-zinc-900 text-rose-100'
                                        : 'border-zinc-700/80 bg-gradient-to-br from-zinc-800 to-zinc-900 text-zinc-100'
                                }`}
                            >
                                {counterpartInitials}
                            </div>
                            <p className="mt-3 text-sm font-semibold text-zinc-100">
                                Say hi to {conversation.counterpart.display_name}
                            </p>
                            <p className="mt-1 max-w-xs text-xs leading-5 text-zinc-400">
                                Chat here to agree on Services, KES Rates, and timing. Payment is settled off-platform.
                            </p>
                        </div>
                    ) : (
                        <div className="flex flex-col">
                            {messages.map((message, index) => {
                                const prev = index > 0 ? messages[index - 1] : null;
                                const next = index < messages.length - 1 ? messages[index + 1] : null;
                                const isMine = currentUser?.id === message.sender_id;
                                const showDayDivider =
                                    prev === null || getDayKey(prev.created_at) !== getDayKey(message.created_at);
                                const isFirstInGroup = prev === null || !isSameMessageGroup(prev, message);
                                const isLastInGroup = next === null || !isSameMessageGroup(message, next);
                                const radiusClass = getBubbleRadiusClass(isMine, isFirstInGroup, isLastInGroup);

                                return (
                                    <div key={message.id}>
                                        {showDayDivider && (
                                            <div className="my-3 flex items-center justify-center">
                                                <span className="rounded-full border border-zinc-800/80 bg-zinc-900/90 px-3 py-0.5 text-[10px] font-medium text-zinc-400">
                                                    {formatDayDivider(message.created_at)}
                                                </span>
                                            </div>
                                        )}

                                        <div
                                            className={`flex items-end gap-2 ${
                                                isMine ? 'justify-end' : 'justify-start'
                                            } ${isFirstInGroup ? 'mt-2.5' : 'mt-1'}`}
                                        >
                                            {!isMine && (
                                                <div className="w-7 shrink-0">
                                                    {isLastInGroup && (
                                                        <div
                                                            aria-hidden="true"
                                                            className={`flex h-7 w-7 items-center justify-center rounded-full border text-[10px] font-semibold ${
                                                                isCounterpartWorker
                                                                    ? 'border-rose-500/35 bg-rose-500/15 text-rose-100'
                                                                    : 'border-zinc-700 bg-zinc-800 text-zinc-200'
                                                            }`}
                                                        >
                                                            {counterpartInitials}
                                                        </div>
                                                    )}
                                                </div>
                                            )}

                                            <div
                                                className={`max-w-[80%] px-3.5 py-2 text-[14px] leading-[1.45] sm:max-w-[72%] ${radiusClass} ${
                                                    isMine
                                                        ? 'bg-gradient-to-br from-rose-500 to-rose-600 text-white shadow-sm shadow-rose-950/40'
                                                        : 'border border-zinc-800/90 bg-zinc-900 text-zinc-100'
                                                }`}
                                            >
                                                <p className="break-words whitespace-pre-wrap">
                                                    {message.body}
                                                    <span
                                                        className={`ml-2 inline-block align-bottom text-[10px] leading-none whitespace-nowrap select-none ${
                                                            isMine ? 'text-rose-100/80' : 'text-zinc-500'
                                                        }`}
                                                    >
                                                        {formatTime(message.created_at)}
                                                    </span>
                                                </p>
                                            </div>
                                        </div>
                                    </div>
                                );
                            })}
                        </div>
                    )}
                    <div ref={bottomRef} />
                </div>
            </section>

            {/* Docked Chat Composer / Closed Status Footer */}
            {isOpen ? (
                <form
                    onSubmit={handleSendMessage}
                    className="shrink-0 border-t border-zinc-800/80 bg-zinc-950/95 px-3 py-2.5 pb-[calc(0.625rem+env(safe-area-inset-bottom))] backdrop-blur"
                >
                    <label htmlFor="message-body" className="sr-only">
                        Text message
                    </label>

                    <div className="flex items-end gap-2 rounded-3xl border border-zinc-800 bg-zinc-900/90 py-1.5 pr-1.5 pl-4 transition focus-within:border-rose-500/60 focus-within:ring-1 focus-within:ring-rose-500/20">
                        <textarea
                            ref={textareaRef}
                            id="message-body"
                            rows={1}
                            maxLength={2000}
                            value={messageForm.data.body}
                            onChange={(e) => messageForm.setData('body', e.target.value)}
                            onKeyDown={handleComposerKeyDown}
                            placeholder={`Message ${conversation.counterpart.display_name}...`}
                            className="max-h-[120px] min-h-[24px] flex-1 resize-none bg-transparent py-1.5 text-sm leading-5 text-zinc-100 placeholder:text-zinc-500 focus:outline-none"
                        />

                        <button
                            type="submit"
                            aria-label="Send Message"
                            title="Send Message"
                            disabled={messageForm.processing || messageForm.data.body.trim() === ''}
                            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-rose-500 text-white transition hover:bg-rose-400 active:scale-95 disabled:cursor-not-allowed disabled:bg-zinc-800 disabled:text-zinc-500"
                        >
                            {messageForm.processing ? (
                                <svg
                                    viewBox="0 0 24 24"
                                    fill="none"
                                    aria-hidden="true"
                                    className="h-4 w-4 animate-spin"
                                    stroke="currentColor"
                                    strokeWidth={2.2}
                                >
                                    <circle cx="12" cy="12" r="9" className="opacity-25" />
                                    <path strokeLinecap="round" d="M21 12a9 9 0 0 0-9-9" />
                                </svg>
                            ) : (
                                <svg
                                    viewBox="0 0 20 20"
                                    fill="currentColor"
                                    aria-hidden="true"
                                    className="h-4 w-4 translate-x-0.5"
                                >
                                    <path d="M3.105 2.289a.75.75 0 0 0-.826.95l1.414 4.925A1.5 1.5 0 0 0 5.135 9.25h6.115a.75.75 0 0 1 0 1.5H5.135a1.5 1.5 0 0 0-1.442 1.086l-1.414 4.926a.75.75 0 0 0 .826.95 28.896 28.896 0 0 0 15.293-7.154.75.75 0 0 0 0-1.115A28.897 28.897 0 0 0 3.105 2.289Z" />
                                </svg>
                            )}
                        </button>
                    </div>

                    {(messageForm.errors.body || messageForm.data.body.length >= 1700) && (
                        <div className="mt-1.5 flex items-center justify-between gap-2 px-2">
                            <p className="text-xs text-rose-300">{messageForm.errors.body ?? ''}</p>
                            {messageForm.data.body.length >= 1700 && (
                                <span className="text-[11px] text-zinc-500">{messageForm.data.body.length}/2000</span>
                            )}
                        </div>
                    )}
                </form>
            ) : (
                <section
                    role="status"
                    className={`shrink-0 border-t px-4 py-3.5 pb-[calc(0.875rem+env(safe-area-inset-bottom))] text-center ${
                        isBlocked ? 'border-rose-500/30 bg-rose-500/10' : 'border-zinc-800/80 bg-zinc-900/80'
                    }`}
                >
                    <p className={`text-xs font-semibold ${isBlocked ? 'text-rose-200' : 'text-zinc-300'}`}>
                        {isBlocked ? 'Conversation closed — Blocked' : `This Conversation is ${conversation.status}.`}
                    </p>
                    <p className={`mt-0.5 text-xs ${isBlocked ? 'text-rose-200/80' : 'text-zinc-500'}`}>
                        {isBlocked
                            ? 'Live location sharing, Link-Up controls, and messaging have been permanently disabled.'
                            : 'New messages can no longer be sent.'}
                    </p>
                </section>
            )}

            <LocationPermissionModal
                open={pendingLocationReason !== null}
                reason={pendingLocationReason ?? 'link_up_live'}
                busy={locationBusy === 'live' || locationBusy === 'pin' || goingOnline !== null}
                onConfirm={handleConfirmLinkUpLocationModal}
                onCancel={() => setPendingLocationReason(null)}
            />
        </div>
    );
}
