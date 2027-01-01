import { Link, router, usePage } from '@inertiajs/react';
import { type FormEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { FuzzyScanMap } from '@/components/FuzzyScanMap';
import { LocationPermissionModal } from '@/components/LocationPermissionModal';
import { PokeModal } from '@/components/PokeModal';
import { formatKes } from '@/lib/format';
import { describeGeolocationError, type GeolocationErrorInfo, useLocationPermission } from '@/lib/geolocation';
import {
    buildScanStateKey,
    readSavedScanState,
    reconcileScopedWorkerIds,
    type SavedScanMapViewport,
    saveScanState,
    type ScanViewMode,
} from '@/lib/scanState';
import type { ScanFilters, ScanResultCard, Service, SharedProps } from '@/types/mpoko';

interface Props {
    services: Service[];
    results: ScanResultCard[];
    totalCount?: number;
    hasLocation: boolean;
    filters: ScanFilters;
}

type GeoErrorState = GeolocationErrorInfo | null;
type ScanPhase = 'idle' | 'locating' | 'scanning';
type ScanTriggerKind = 'manual' | 'auto' | 'filter';

interface PendingScanRequest {
    radiusKm: number;
    serviceId: string;
    maxRateKes: string;
}

interface StatusToast {
    message: string;
    tone: 'success' | 'info';
}

const AUTO_REFRESH_INTERVAL_MS = 3_600_000;
const STATUS_TOAST_DURATION_MS = 4500;

function buildQueryParams(
    lat: number,
    lng: number,
    radiusKm: number,
    serviceId: string,
    maxRateKes: string,
): Record<string, string | number> {
    const params: Record<string, string | number> = {
        lat: lat.toFixed(6),
        lng: lng.toFixed(6),
    };

    const trimmedRate = maxRateKes.trim();
    if (trimmedRate !== '') {
        params.max_rate_kes = trimmedRate;
    }

    params.radius_km = radiusKm;

    if (serviceId !== '') {
        params.service_id = serviceId;
    }

    return params;
}

function buildProfileQueryString(filters: ScanFilters): string {
    const search = new URLSearchParams();
    if (filters.lat !== null && filters.lng !== null) {
        search.set('lat', filters.lat.toFixed(6));
        search.set('lng', filters.lng.toFixed(6));
    }
    if (filters.max_rate_kes !== null) {
        search.set('max_rate_kes', String(filters.max_rate_kes));
    }
    search.set('radius_km', String(filters.radius_km));
    if (filters.service_id !== null) {
        search.set('service_id', String(filters.service_id));
    }

    const encoded = search.toString();
    return encoded ? `?${encoded}` : '';
}

function formatRelativeFreshness(lastScannedAt: number | null, nowMs: number): string {
    if (lastScannedAt === null) {
        return 'Updated just now';
    }

    const elapsedSeconds = Math.max(0, Math.floor((nowMs - lastScannedAt) / 1000));
    if (elapsedSeconds < 45) {
        return 'Updated just now';
    }

    const elapsedMinutes = Math.floor(elapsedSeconds / 60);
    if (elapsedMinutes < 60) {
        return `Updated ${elapsedMinutes}m ago`;
    }

    const elapsedHours = Math.floor(elapsedMinutes / 60);
    return `Updated ${elapsedHours}h ago`;
}

function formatClockTime(timestampMs: number | null): string | null {
    if (timestampMs === null) {
        return null;
    }
    try {
        return new Date(timestampMs).toLocaleTimeString([], {
            hour: 'numeric',
            minute: '2-digit',
        });
    } catch {
        return null;
    }
}

function getDisplayInitials(displayName: string): string {
    const parts = displayName.trim().split(/\s+/).filter(Boolean);
    if (parts.length === 0) {
        return '?';
    }
    if (parts.length === 1) {
        return parts[0].slice(0, 2).toUpperCase();
    }
    return `${parts[0][0] ?? ''}${parts[1][0] ?? ''}`.toUpperCase();
}

export default function Scan({ services, results, totalCount, hasLocation, filters }: Props) {
    const { props: sharedProps } = usePage<SharedProps>();
    const userId = sharedProps.auth.user?.id ?? null;
    const scanKey = useMemo(() => buildScanStateKey(filters), [filters]);
    const initialSavedState = hasLocation ? readSavedScanState(userId, scanKey) : null;
    const effectiveTotalCount = Math.max(totalCount ?? results.length, results.length);
    const isTruncated = effectiveTotalCount > results.length;

    const [radiusKm, setRadiusKm] = useState<number>(filters.radius_km);
    const [serviceId, setServiceId] = useState<string>(filters.service_id ? String(filters.service_id) : '');
    const [maxRateKes, setMaxRateKes] = useState<string>(filters.max_rate_kes ? String(filters.max_rate_kes) : '');
    const [scanPhase, setScanPhase] = useState<ScanPhase>('idle');
    const [activeTrigger, setActiveTrigger] = useState<ScanTriggerKind>('manual');
    const [scanningRadiusKm, setScanningRadiusKm] = useState<number>(filters.radius_km);
    const [geoError, setGeoError] = useState<GeoErrorState>(null);
    const [requestError, setRequestError] = useState<string | null>(null);
    const [locationAccuracyM, setLocationAccuracyM] = useState<number | null>(
        () => initialSavedState?.locationAccuracyM ?? null,
    );
    const [accuracyNoticeDismissed, setAccuracyNoticeDismissed] = useState(
        () => initialSavedState?.accuracyNoticeDismissed ?? false,
    );
    const [pendingScan, setPendingScan] = useState<PendingScanRequest | null>(null);
    const [viewMode, setViewMode] = useState<ScanViewMode>(() => initialSavedState?.viewMode ?? 'map');
    const [filtersOpen, setFiltersOpen] = useState(false);
    const [selectedWorkerId, setSelectedWorkerId] = useState<number | null>(() => {
        const savedId = initialSavedState?.selectedWorkerId ?? null;
        return savedId !== null && results.some((item) => item.worker_id === savedId) ? savedId : null;
    });
    const [scopedWorkerIds, setScopedWorkerIds] = useState<number[] | null>(() =>
        reconcileScopedWorkerIds(
            initialSavedState?.scopedWorkerIds,
            results.map((item) => item.worker_id),
        ),
    );
    const [pokeModalOpen, setPokeModalOpen] = useState(false);
    const [pokeServiceIds, setPokeServiceIds] = useState<number[]>([]);
    const [mapViewport, setMapViewport] = useState<SavedScanMapViewport | null>(
        () => initialSavedState?.viewport ?? null,
    );
    const [lastScannedAt, setLastScannedAt] = useState<number | null>(() => initialSavedState?.lastScannedAt ?? null);
    const [nowMs, setNowMs] = useState<number>(0);
    const [lastScanWasAuto, setLastScanWasAuto] = useState(() => initialSavedState?.lastScanWasAuto ?? false);
    const [statusToast, setStatusToast] = useState<StatusToast | null>(null);

    const autoRequestedRef = useRef(false);
    const scanPhaseRef = useRef<ScanPhase>('idle');
    const hasLocationRef = useRef<boolean>(hasLocation);
    const toastTimerRef = useRef<number | null>(null);

    scanPhaseRef.current = scanPhase;
    hasLocationRef.current = hasLocation;

    const { permissionState, isGranted, isDenied, markGranted, markDenied, checkPermissionNow } =
        useLocationPermission();

    const showToast = useCallback((message: string, tone: StatusToast['tone'] = 'success') => {
        if (toastTimerRef.current !== null) {
            window.clearTimeout(toastTimerRef.current);
            toastTimerRef.current = null;
        }
        setStatusToast({ message, tone });
        toastTimerRef.current = window.setTimeout(() => {
            setStatusToast(null);
            toastTimerRef.current = null;
        }, STATUS_TOAST_DURATION_MS);
    }, []);

    useEffect(() => {
        return () => {
            if (toastTimerRef.current !== null) {
                window.clearTimeout(toastTimerRef.current);
            }
        };
    }, []);

    // Keep form inputs aligned when server filters change.
    useEffect(() => {
        setRadiusKm(filters.radius_km);
        setServiceId(filters.service_id ? String(filters.service_id) : '');
        setMaxRateKes(filters.max_rate_kes ? String(filters.max_rate_kes) : '');
    }, [filters.radius_km, filters.service_id, filters.max_rate_kes]);

    // Initialize client-side freshness clock once mounted (keeps SSR hydration deterministic).
    useEffect(() => {
        const now = Date.now();
        setNowMs(now);
        if (hasLocation && lastScannedAt === null) {
            setLastScannedAt(now);
        }
    }, [hasLocation, lastScannedAt]);

    // Tick the relative freshness label every 30 seconds while showing Scan results.
    useEffect(() => {
        if (!hasLocation || typeof window === 'undefined') {
            return;
        }

        const interval = window.setInterval(() => {
            setNowMs(Date.now());
        }, 30_000);

        return () => {
            window.clearInterval(interval);
        };
    }, [hasLocation]);

    // Automatically clear selected Sex Worker if they are no longer in the latest results.
    useEffect(() => {
        if (selectedWorkerId !== null && !results.some((item) => item.worker_id === selectedWorkerId)) {
            setSelectedWorkerId(null);
        }
    }, [results, selectedWorkerId]);

    // Keep any area-scoped worker list aligned with the latest Scan results.
    useEffect(() => {
        const availableIds = results.map((item) => item.worker_id);
        setScopedWorkerIds((prev) => {
            const next = reconcileScopedWorkerIds(prev, availableIds);
            if (prev === next) {
                return prev;
            }
            if (
                prev !== null &&
                next !== null &&
                prev.length === next.length &&
                prev.every((id, index) => id === next[index])
            ) {
                return prev;
            }
            return next;
        });
    }, [results]);

    useEffect(() => {
        setPokeModalOpen(false);
        setPokeServiceIds([]);
    }, [selectedWorkerId]);

    // Persist Scan UI and map viewport in memory so returning from a profile restores state seamlessly.
    useEffect(() => {
        if (!hasLocation || userId === null) {
            return;
        }

        saveScanState({
            userId,
            scanKey,
            viewMode,
            selectedWorkerId,
            scopedWorkerIds,
            lastScannedAt,
            lastScanWasAuto,
            locationAccuracyM,
            accuracyNoticeDismissed,
            viewport: mapViewport && mapViewport.scanKey === scanKey ? mapViewport : null,
        });
    }, [
        hasLocation,
        userId,
        scanKey,
        viewMode,
        selectedWorkerId,
        scopedWorkerIds,
        lastScannedAt,
        lastScanWasAuto,
        locationAccuracyM,
        accuracyNoticeDismissed,
        mapViewport,
    ]);

    const handleViewportChange = useCallback((viewport: SavedScanMapViewport) => {
        setMapViewport(viewport);
    }, []);

    const executeScan = useCallback(
        (
            lat: number,
            lng: number,
            nextRadius: number,
            nextServiceId: string,
            nextMaxRate: string,
            trigger: ScanTriggerKind = 'manual',
        ) => {
            const wasPreScan = !hasLocationRef.current;
            setActiveTrigger(trigger);
            setScanningRadiusKm(nextRadius);
            setScanPhase('scanning');
            setRequestError(null);
            router.flushAll();

            router.get('/scan', buildQueryParams(lat, lng, nextRadius, nextServiceId, nextMaxRate), {
                only: ['results', 'totalCount', 'hasLocation', 'filters'],
                preserveState: true,
                preserveScroll: true,
                replace: true,
                onSuccess: (page) => {
                    const nextProps = page.props as unknown as Partial<Props>;
                    const nextResults = Array.isArray(nextProps.results) ? nextProps.results : [];
                    const nextTotalCount =
                        typeof nextProps.totalCount === 'number'
                            ? Math.max(nextProps.totalCount, nextResults.length)
                            : nextResults.length;
                    const effectiveRadius = nextProps.filters?.radius_km ?? nextRadius;
                    const completedAt = Date.now();

                    setLastScannedAt(completedAt);
                    setNowMs(completedAt);
                    setLastScanWasAuto(trigger === 'auto');
                    setScopedWorkerIds(null);
                    setGeoError(null);
                    setRequestError(null);
                    setFiltersOpen(false);

                    if (nextResults.length > 0) {
                        const isNextTruncated = nextTotalCount > nextResults.length;
                        const message =
                            trigger === 'auto'
                                ? isNextTruncated
                                    ? `Auto-refreshed · Top ${nextResults.length} of ${nextTotalCount} Online nearby`
                                    : `Auto-refreshed · ${nextResults.length} Online nearby`
                                : isNextTruncated
                                  ? `Found ${nextTotalCount} Online Sex Workers within ${effectiveRadius} km · Showing top ${nextResults.length} by distance & ratings`
                                  : `Found ${nextTotalCount} Online ${nextTotalCount === 1 ? 'Sex Worker' : 'Sex Workers'} within ${effectiveRadius} km`;
                        showToast(message, 'success');
                    }

                    if (typeof window !== 'undefined' && (wasPreScan || nextResults.length === 0)) {
                        window.scrollTo({ top: 0, behavior: 'smooth' });
                    }
                },
                onError: (errors) => {
                    const firstMessage = Object.values(errors).find(
                        (value): value is string => typeof value === 'string' && value.trim().length > 0,
                    );
                    setRequestError(firstMessage ?? 'Could not complete your Scan right now. Please try again.');
                },
                onFinish: () => {
                    setScanPhase('idle');
                },
            });
        },
        [showToast],
    );

    const requestLocationAndScan = useCallback(
        (nextRadius: number, nextServiceId: string, nextMaxRate: string, trigger: ScanTriggerKind = 'manual') => {
            setGeoError(null);
            setRequestError(null);

            if (typeof window === 'undefined' || !('geolocation' in navigator)) {
                setGeoError({
                    denied: false,
                    message: 'Your browser does not support Geolocation, which is required to run a nearby Scan.',
                });
                return;
            }

            setActiveTrigger(trigger);
            setScanningRadiusKm(nextRadius);
            setScanPhase('locating');

            const onSuccess = (position: GeolocationPosition) => {
                markGranted();
                setLocationAccuracyM(Number.isFinite(position.coords.accuracy) ? position.coords.accuracy : null);
                setAccuracyNoticeDismissed(false);
                executeScan(
                    position.coords.latitude,
                    position.coords.longitude,
                    nextRadius,
                    nextServiceId,
                    nextMaxRate,
                    trigger,
                );
            };

            const onFinalError = (error: GeolocationPositionError) => {
                setScanPhase('idle');
                const described = describeGeolocationError(error, 'scan');
                if (described.denied) {
                    markDenied();
                }
                setGeoError(described);
            };

            navigator.geolocation.getCurrentPosition(
                onSuccess,
                (error) => {
                    if (error.code === error.PERMISSION_DENIED) {
                        onFinalError(error);
                        return;
                    }
                    // Fall back to coarse network location only if high-accuracy GPS fails or times out.
                    navigator.geolocation.getCurrentPosition(onSuccess, onFinalError, {
                        enableHighAccuracy: false,
                        timeout: 10000,
                        maximumAge: 60000,
                    });
                },
                { enableHighAccuracy: true, timeout: 10000, maximumAge: 15000 },
            );
        },
        [executeScan, markDenied, markGranted],
    );

    const runAutoRefresh = useCallback(() => {
        if (scanPhaseRef.current !== 'idle') {
            return;
        }
        const fallbackLat = filters.lat;
        const fallbackLng = filters.lng;
        const currentServiceId = filters.service_id !== null ? String(filters.service_id) : '';
        const currentMaxRate = filters.max_rate_kes !== null ? String(filters.max_rate_kes) : '';

        if (typeof window === 'undefined' || !('geolocation' in navigator)) {
            if (fallbackLat !== null && fallbackLng !== null) {
                executeScan(fallbackLat, fallbackLng, filters.radius_km, currentServiceId, currentMaxRate, 'auto');
            }
            return;
        }

        setActiveTrigger('auto');
        setScanningRadiusKm(filters.radius_km);
        setScanPhase('locating');

        navigator.geolocation.getCurrentPosition(
            (position) => {
                markGranted();
                setLocationAccuracyM(Number.isFinite(position.coords.accuracy) ? position.coords.accuracy : null);
                executeScan(
                    position.coords.latitude,
                    position.coords.longitude,
                    filters.radius_km,
                    currentServiceId,
                    currentMaxRate,
                    'auto',
                );
            },
            () => {
                // Silent fallback to last known Scan origin so background auto-refresh still succeeds.
                if (fallbackLat !== null && fallbackLng !== null) {
                    executeScan(fallbackLat, fallbackLng, filters.radius_km, currentServiceId, currentMaxRate, 'auto');
                } else {
                    setScanPhase('idle');
                }
            },
            { enableHighAccuracy: true, timeout: 10000, maximumAge: 30000 },
        );
    }, [
        executeScan,
        filters.lat,
        filters.lng,
        filters.max_rate_kes,
        filters.radius_km,
        filters.service_id,
        markGranted,
    ]);

    // Auto-scan on initial load ONLY when location permission is already granted.
    useEffect(() => {
        if (hasLocation || autoRequestedRef.current || permissionState !== 'granted') {
            return;
        }
        autoRequestedRef.current = true;
        requestLocationAndScan(filters.radius_km, serviceId, maxRateKes, 'manual');
    }, [hasLocation, permissionState, filters.radius_km, serviceId, maxRateKes, requestLocationAndScan]);

    // 1-hour automatic refresh active ONLY while in the map-first results state.
    const autoRefreshActive = hasLocation && results.length > 0 && viewMode === 'map';

    useEffect(() => {
        if (!autoRefreshActive || lastScannedAt === null || typeof window === 'undefined') {
            return;
        }

        const scheduleRefresh = () => {
            const elapsed = Date.now() - lastScannedAt;
            const remaining = Math.max(0, AUTO_REFRESH_INTERVAL_MS - elapsed);
            return window.setTimeout(() => {
                runAutoRefresh();
            }, remaining);
        };

        const timerId = scheduleRefresh();

        const handleVisibilityChange = () => {
            if (document.visibilityState === 'visible' && Date.now() - lastScannedAt >= AUTO_REFRESH_INTERVAL_MS) {
                runAutoRefresh();
            }
        };

        document.addEventListener('visibilitychange', handleVisibilityChange);

        return () => {
            window.clearTimeout(timerId);
            document.removeEventListener('visibilitychange', handleVisibilityChange);
        };
    }, [autoRefreshActive, lastScannedAt, runAutoRefresh]);

    async function handleScanTrigger(nextRadius: number, nextServiceId: string, nextMaxRate: string) {
        if (scanPhase !== 'idle') {
            return;
        }

        const currentPermission = await checkPermissionNow();
        if (currentPermission === 'granted') {
            requestLocationAndScan(nextRadius, nextServiceId, nextMaxRate, 'manual');
            return;
        }

        setPendingScan({
            radiusKm: nextRadius,
            serviceId: nextServiceId,
            maxRateKes: nextMaxRate,
        });
    }

    function handleConfirmPermissionModal() {
        const target = pendingScan ?? { radiusKm, serviceId, maxRateKes };
        setPendingScan(null);
        requestLocationAndScan(target.radiusKm, target.serviceId, target.maxRateKes, 'manual');
    }

    function handleFilterSubmit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (scanPhase !== 'idle') {
            return;
        }
        if (filters.lat !== null && filters.lng !== null) {
            executeScan(filters.lat, filters.lng, radiusKm, serviceId, maxRateKes, 'filter');
            return;
        }

        void handleScanTrigger(radiusKm, serviceId, maxRateKes);
    }

    function handleResetFilters() {
        setRadiusKm(10);
        setServiceId('');
        setMaxRateKes('');
        if (filters.lat !== null && filters.lng !== null) {
            executeScan(filters.lat, filters.lng, 10, '', '', 'filter');
        }
    }

    function applyQuickFilterRecovery(nextRadius: number, nextServiceId: string, nextMaxRate: string) {
        setRadiusKm(nextRadius);
        setServiceId(nextServiceId);
        setMaxRateKes(nextMaxRate);
        if (filters.lat !== null && filters.lng !== null) {
            executeScan(filters.lat, filters.lng, nextRadius, nextServiceId, nextMaxRate, 'filter');
        } else {
            void handleScanTrigger(nextRadius, nextServiceId, nextMaxRate);
        }
    }

    const handleSelectWorker = useCallback((worker: ScanResultCard | null) => {
        setSelectedWorkerId(worker ? worker.worker_id : null);
    }, []);

    const handleOpenListFromMap = useCallback((scopedWorkers?: ScanResultCard[]) => {
        if (scopedWorkers && scopedWorkers.length > 0) {
            setScopedWorkerIds(scopedWorkers.map((worker) => worker.worker_id));
        } else {
            setScopedWorkerIds(null);
        }
        setSelectedWorkerId(null);
        setViewMode('list');
        if (typeof window !== 'undefined') {
            window.scrollTo({ top: 0, behavior: 'auto' });
        }
    }, []);

    const profileQueryString = useMemo(() => buildProfileQueryString(filters), [filters]);
    const selectedWorker = useMemo(
        () =>
            selectedWorkerId !== null ? (results.find((item) => item.worker_id === selectedWorkerId) ?? null) : null,
        [results, selectedWorkerId],
    );
    const { displayedListResults, isAreaScoped } = useMemo(() => {
        if (scopedWorkerIds === null) {
            return { displayedListResults: results, isAreaScoped: false };
        }
        const scopedSet = new Set(scopedWorkerIds);
        const filtered = results.filter((item) => scopedSet.has(item.worker_id));
        if (filtered.length === 0) {
            return { displayedListResults: results, isAreaScoped: false };
        }
        return { displayedListResults: filtered, isAreaScoped: true };
    }, [results, scopedWorkerIds]);
    const activeServiceName = useMemo(() => {
        if (filters.service_id === null) {
            return null;
        }
        return services.find((service) => service.id === filters.service_id)?.name ?? null;
    }, [filters.service_id, services]);

    const activeFilterCount =
        (filters.radius_km !== 10 ? 1 : 0) +
        (filters.service_id !== null ? 1 : 0) +
        (filters.max_rate_kes !== null ? 1 : 0);

    const hasNonDefaultFilters = activeFilterCount > 0;
    const isBusy = scanPhase !== 'idle';
    const locationReady = isGranted || hasLocation;

    const livePhaseLabel =
        scanPhase === 'locating'
            ? 'Getting your location…'
            : scanPhase === 'scanning'
              ? activeTrigger === 'auto'
                  ? 'Refreshing Scan…'
                  : hasLocation
                    ? 'Refreshing Scan…'
                    : `Scanning within ${scanningRadiusKm} km…`
              : null;

    const freshnessLabel = formatRelativeFreshness(lastScannedAt, nowMs);
    const scannedClockTime = formatClockTime(lastScannedAt);

    // State 2: Map-First (Results Found)
    if (hasLocation && results.length > 0) {
        return (
            <div className="flex flex-1 flex-col">
                <h1 className="sr-only">Scan Nearby Sex Workers</h1>

                <section
                    aria-label="Scan controls"
                    className="border-b border-zinc-800/80 bg-zinc-950/95 px-3 py-2.5 sm:rounded-t-2xl sm:border sm:border-b-0 sm:px-4"
                >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="min-w-0 flex-1">
                            <div className="flex items-center gap-2">
                                <span aria-hidden="true" className="h-2 w-2 shrink-0 rounded-full bg-emerald-400" />
                                <p className="truncate text-sm font-semibold text-white">
                                    {isTruncated
                                        ? `Top ${results.length} of ${effectiveTotalCount} Online within ${filters.radius_km} km`
                                        : `${results.length} Online within ${filters.radius_km} km`}
                                </p>
                            </div>
                            <p className="mt-0.5 truncate text-[11px] text-zinc-400">
                                Ranked by distance &amp; ratings · {freshnessLabel}
                                {viewMode === 'map' ? ' · Auto-refreshes hourly' : ''}
                            </p>
                        </div>

                        <div className="flex items-center gap-1.5">
                            <button
                                type="button"
                                aria-label="Refresh Scan"
                                onClick={() => void handleScanTrigger(radiusKm, serviceId, maxRateKes)}
                                disabled={isBusy}
                                className="inline-flex min-h-[44px] cursor-pointer items-center gap-1.5 rounded-xl border border-zinc-800 bg-zinc-900 px-3 text-xs font-medium text-zinc-100 transition hover:border-zinc-700 hover:bg-zinc-800 disabled:cursor-wait disabled:opacity-60"
                            >
                                <svg
                                    viewBox="0 0 24 24"
                                    fill="none"
                                    aria-hidden="true"
                                    className={`h-4 w-4 shrink-0 ${isBusy ? 'animate-spin text-rose-400' : 'text-zinc-300'}`}
                                    stroke="currentColor"
                                    strokeWidth={2}
                                >
                                    <path
                                        strokeLinecap="round"
                                        strokeLinejoin="round"
                                        d="M21 12a9 9 0 1 1-2.64-6.36M21 3v6h-6"
                                    />
                                </svg>
                                <span>Refresh</span>
                            </button>

                            <button
                                type="button"
                                aria-expanded={filtersOpen}
                                aria-controls="scan-filter-drawer"
                                onClick={() => setFiltersOpen((prev) => !prev)}
                                className={`inline-flex min-h-[44px] cursor-pointer items-center gap-1.5 rounded-xl border px-3 text-xs font-medium transition ${
                                    filtersOpen || activeFilterCount > 0
                                        ? 'border-rose-500/40 bg-rose-500/15 text-rose-200'
                                        : 'border-zinc-800 bg-zinc-900 text-zinc-100 hover:border-zinc-700 hover:bg-zinc-800'
                                }`}
                            >
                                <svg
                                    viewBox="0 0 24 24"
                                    fill="none"
                                    aria-hidden="true"
                                    className="h-4 w-4 shrink-0"
                                    stroke="currentColor"
                                    strokeWidth={1.9}
                                >
                                    <path strokeLinecap="round" strokeLinejoin="round" d="M4 6h16M7 12h10M10 18h4" />
                                </svg>
                                <span>Filters</span>
                                {activeFilterCount > 0 && (
                                    <span className="inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-rose-500 px-1.5 text-[10px] font-bold text-white">
                                        {activeFilterCount}
                                    </span>
                                )}
                            </button>

                            <div
                                role="group"
                                aria-label="View mode"
                                className="inline-flex min-h-[44px] items-center rounded-xl border border-zinc-800 bg-zinc-900 p-0.5"
                            >
                                <button
                                    type="button"
                                    aria-pressed={viewMode === 'map'}
                                    onClick={() => {
                                        setViewMode('map');
                                        setScopedWorkerIds(null);
                                    }}
                                    className={`min-h-[38px] cursor-pointer rounded-lg px-2.5 text-xs font-semibold transition ${
                                        viewMode === 'map'
                                            ? 'bg-rose-500 text-white shadow-sm'
                                            : 'text-zinc-400 hover:text-zinc-100'
                                    }`}
                                >
                                    Map
                                </button>
                                <button
                                    type="button"
                                    aria-pressed={viewMode === 'list'}
                                    onClick={() => {
                                        setViewMode('list');
                                        setScopedWorkerIds(null);
                                    }}
                                    className={`min-h-[38px] cursor-pointer rounded-lg px-2.5 text-xs font-semibold transition ${
                                        viewMode === 'list'
                                            ? 'bg-rose-500 text-white shadow-sm'
                                            : 'text-zinc-400 hover:text-zinc-100'
                                    }`}
                                >
                                    List
                                </button>
                            </div>
                        </div>
                    </div>

                    {filtersOpen && (
                        <form
                            id="scan-filter-drawer"
                            onSubmit={handleFilterSubmit}
                            className="mt-3 space-y-3 border-t border-zinc-800/80 pt-3"
                        >
                            <div className="space-y-1.5">
                                <div className="flex items-center justify-between text-xs">
                                    <label htmlFor="scan-radius" className="font-medium text-zinc-300">
                                        Scan Radius
                                    </label>
                                    <span className="font-semibold text-rose-300">{radiusKm} km</span>
                                </div>
                                <input
                                    id="scan-radius"
                                    name="radius_km"
                                    type="range"
                                    min={1}
                                    max={25}
                                    step={1}
                                    value={radiusKm}
                                    onChange={(event) => setRadiusKm(Number(event.target.value))}
                                    className="w-full accent-rose-500"
                                />
                                <div className="flex justify-between text-[11px] text-zinc-500">
                                    <span>1 km</span>
                                    <span>10 km</span>
                                    <span>25 km</span>
                                </div>
                            </div>

                            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                                <div className="space-y-1">
                                    <label htmlFor="scan-service" className="block text-xs font-medium text-zinc-300">
                                        Service
                                    </label>
                                    <select
                                        id="scan-service"
                                        name="service_id"
                                        value={serviceId}
                                        onChange={(event) => setServiceId(event.target.value)}
                                        className="min-h-[40px] w-full rounded-xl border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-white focus:border-rose-500 focus:outline-none"
                                    >
                                        <option value="">All Services</option>
                                        {services.map((service) => (
                                            <option key={service.id} value={service.id}>
                                                {service.name}
                                            </option>
                                        ))}
                                    </select>
                                </div>

                                <div className="space-y-1">
                                    <label htmlFor="scan-max-rate" className="block text-xs font-medium text-zinc-300">
                                        Max Rate (KES)
                                    </label>
                                    <input
                                        id="scan-max-rate"
                                        name="max_rate_kes"
                                        type="number"
                                        inputMode="numeric"
                                        min={1}
                                        step={1}
                                        placeholder="Any"
                                        value={maxRateKes}
                                        onChange={(event) => setMaxRateKes(event.target.value)}
                                        className="min-h-[40px] w-full rounded-xl border border-zinc-800 bg-zinc-900 px-3 py-2 text-xs text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                    />
                                </div>
                            </div>

                            <div className="flex items-center gap-2">
                                <button
                                    type="submit"
                                    disabled={isBusy}
                                    className="min-h-[42px] flex-1 cursor-pointer rounded-xl bg-rose-500 px-4 py-2 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                                >
                                    {isBusy ? 'Updating Scan…' : 'Apply Filters'}
                                </button>
                                {(serviceId !== '' || maxRateKes !== '' || radiusKm !== 10 || hasNonDefaultFilters) && (
                                    <button
                                        type="button"
                                        onClick={handleResetFilters}
                                        disabled={isBusy}
                                        className="min-h-[42px] cursor-pointer rounded-xl border border-zinc-700 bg-zinc-900 px-3.5 py-2 text-xs font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-60"
                                    >
                                        Reset
                                    </button>
                                )}
                            </div>
                        </form>
                    )}
                </section>

                {(geoError || requestError) && (
                    <div
                        role="alert"
                        className="flex flex-wrap items-center justify-between gap-2 border-b border-amber-500/30 bg-amber-500/10 px-3 py-2.5 text-xs text-amber-100 sm:border-x sm:px-4"
                    >
                        <div className="min-w-0 flex-1">
                            <p className="font-semibold text-amber-100">
                                {geoError
                                    ? geoError.denied
                                        ? 'Location Permission Denied'
                                        : 'Could not refresh location'
                                    : 'Scan update failed'}
                            </p>
                            <p className="mt-0.5 text-[11px] text-amber-200/90">
                                {geoError ? geoError.message : requestError}
                            </p>
                        </div>
                        <div className="flex shrink-0 items-center gap-1.5">
                            <button
                                type="button"
                                onClick={() => requestLocationAndScan(radiusKm, serviceId, maxRateKes, 'manual')}
                                disabled={isBusy}
                                className="min-h-[36px] cursor-pointer rounded-lg bg-amber-400 px-3 py-1.5 text-xs font-semibold text-zinc-950 transition hover:bg-amber-300 disabled:opacity-60"
                            >
                                Retry
                            </button>
                            <button
                                type="button"
                                aria-label="Dismiss warning"
                                onClick={() => {
                                    setGeoError(null);
                                    setRequestError(null);
                                }}
                                className="min-h-[36px] cursor-pointer rounded-lg border border-amber-500/30 px-2.5 py-1.5 text-xs font-medium text-amber-200 transition hover:bg-amber-500/15"
                            >
                                Dismiss
                            </button>
                        </div>
                    </div>
                )}

                {!geoError &&
                    !requestError &&
                    !accuracyNoticeDismissed &&
                    locationAccuracyM !== null &&
                    locationAccuracyM > 1500 && (
                        <div
                            role="status"
                            className="flex flex-wrap items-center justify-between gap-2 border-b border-sky-500/30 bg-sky-500/10 px-3 py-2 text-xs text-sky-100 sm:border-x sm:px-4"
                        >
                            <p className="min-w-0 flex-1 text-[11px] leading-4 text-sky-100/95">
                                Low location accuracy (~±{(locationAccuracyM / 1000).toFixed(1)} km). Your browser is
                                using network/IP location instead of GPS, so the map center may be off.
                            </p>
                            <div className="flex shrink-0 items-center gap-1.5">
                                <button
                                    type="button"
                                    onClick={() => requestLocationAndScan(radiusKm, serviceId, maxRateKes, 'manual')}
                                    disabled={isBusy}
                                    className="min-h-[32px] cursor-pointer rounded-lg border border-sky-400/40 bg-sky-500/20 px-2.5 py-1 text-[11px] font-semibold text-sky-100 transition hover:bg-sky-500/30 disabled:opacity-60"
                                >
                                    Retry GPS
                                </button>
                                <button
                                    type="button"
                                    aria-label="Dismiss location accuracy notice"
                                    onClick={() => setAccuracyNoticeDismissed(true)}
                                    className="min-h-[32px] cursor-pointer rounded-lg border border-sky-500/30 px-2 py-1 text-[11px] font-medium text-sky-200 transition hover:bg-sky-500/15"
                                >
                                    Dismiss
                                </button>
                            </div>
                        </div>
                    )}

                {viewMode === 'map' && filters.lat !== null && filters.lng !== null ? (
                    <div className="relative isolate flex h-[calc(100dvh-12rem)] min-h-[420px] flex-1 flex-col sm:h-[68vh] sm:min-h-[520px] sm:flex-none sm:overflow-hidden sm:rounded-b-2xl sm:border sm:border-zinc-800/80">
                        <FuzzyScanMap
                            scanKey={scanKey}
                            centerLat={filters.lat}
                            centerLng={filters.lng}
                            radiusKm={filters.radius_km}
                            results={results}
                            totalCount={effectiveTotalCount}
                            selectedWorkerId={selectedWorkerId}
                            onSelectWorker={handleSelectWorker}
                            onOpenList={handleOpenListFromMap}
                            initialViewport={mapViewport}
                            onViewportChange={handleViewportChange}
                        />

                        {(livePhaseLabel || statusToast) && (
                            <div
                                role="status"
                                aria-live="polite"
                                className="pointer-events-none absolute top-12 right-14 left-12 z-20 flex justify-end sm:inset-x-14 sm:top-2.5 sm:justify-center"
                            >
                                <div className="inline-flex max-w-full items-center gap-2 rounded-full border border-zinc-700/90 bg-zinc-950/92 px-3 py-1.5 text-xs font-medium text-zinc-100 shadow-lg shadow-black/50 backdrop-blur">
                                    {livePhaseLabel ? (
                                        <>
                                            <svg
                                                viewBox="0 0 24 24"
                                                fill="none"
                                                aria-hidden="true"
                                                className="h-3.5 w-3.5 shrink-0 animate-spin text-rose-400"
                                                stroke="currentColor"
                                                strokeWidth={2.2}
                                            >
                                                <path strokeLinecap="round" d="M12 3a9 9 0 0 1 9 9" />
                                                <circle cx="12" cy="12" r="9" className="opacity-25" />
                                            </svg>
                                            <span className="truncate">{livePhaseLabel}</span>
                                        </>
                                    ) : (
                                        <>
                                            <span
                                                aria-hidden="true"
                                                className="h-2 w-2 shrink-0 rounded-full bg-emerald-400"
                                            />
                                            <span className="truncate">{statusToast?.message}</span>
                                        </>
                                    )}
                                </div>
                            </div>
                        )}

                        {selectedWorker && (
                            <div className="absolute inset-x-3 bottom-3 z-20 mx-auto w-[calc(100%-1.5rem)] max-w-md">
                                <div
                                    role="region"
                                    aria-label={`${selectedWorker.display_name} preview`}
                                    className="rounded-2xl border border-zinc-700/90 bg-zinc-950/95 p-3.5 shadow-2xl shadow-black/80 backdrop-blur-md"
                                >
                                    <div className="flex items-start gap-3">
                                        <div className="relative h-16 w-16 shrink-0 overflow-hidden rounded-xl border border-zinc-800 bg-zinc-900">
                                            {selectedWorker.cover_photo_url ? (
                                                <img
                                                    src={selectedWorker.cover_photo_url}
                                                    alt={selectedWorker.display_name}
                                                    className="h-full w-full object-cover"
                                                />
                                            ) : (
                                                <div className="flex h-full w-full items-center justify-center bg-zinc-900 text-sm font-bold text-rose-200">
                                                    {getDisplayInitials(selectedWorker.display_name)}
                                                </div>
                                            )}
                                            <span
                                                aria-hidden="true"
                                                className="absolute right-1 bottom-1 h-2.5 w-2.5 rounded-full border-2 border-zinc-950 bg-emerald-400"
                                            />
                                        </div>

                                        <div className="min-w-0 flex-1">
                                            <div className="flex items-start justify-between gap-2">
                                                <div className="min-w-0">
                                                    <h2 className="truncate text-base font-semibold text-white">
                                                        {selectedWorker.display_name}
                                                        {selectedWorker.age > 0 ? `, ${selectedWorker.age}` : ''}
                                                    </h2>
                                                    <div className="mt-0.5 flex flex-wrap items-center gap-1.5 text-xs">
                                                        <span className="inline-flex items-center gap-1 rounded-full border border-emerald-500/35 bg-emerald-500/10 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
                                                            Online
                                                        </span>
                                                        <span className="text-zinc-300">
                                                            {selectedWorker.distance_label}
                                                        </span>
                                                    </div>
                                                </div>

                                                <button
                                                    type="button"
                                                    aria-label="Close preview"
                                                    onClick={() => setSelectedWorkerId(null)}
                                                    className="inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-lg border border-zinc-800 bg-zinc-900 text-zinc-400 transition hover:border-zinc-700 hover:text-white"
                                                >
                                                    <svg
                                                        viewBox="0 0 20 20"
                                                        fill="none"
                                                        aria-hidden="true"
                                                        className="h-4 w-4"
                                                        stroke="currentColor"
                                                        strokeWidth={2}
                                                    >
                                                        <path
                                                            strokeLinecap="round"
                                                            strokeLinejoin="round"
                                                            d="M5 5l10 10M15 5L5 15"
                                                        />
                                                    </svg>
                                                </button>
                                            </div>

                                            <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs">
                                                {selectedWorker.rating_count > 0 &&
                                                selectedWorker.rating_average !== null ? (
                                                    <span className="inline-flex items-center gap-1 rounded-full border border-amber-400/35 bg-amber-400/12 px-2 py-0.5 text-[11px] font-semibold text-amber-200">
                                                        <span aria-hidden="true">&#9733;</span>
                                                        <span>{selectedWorker.rating_average.toFixed(1)}</span>
                                                        <span className="font-normal text-amber-200/80">
                                                            ({selectedWorker.rating_count})
                                                        </span>
                                                    </span>
                                                ) : (
                                                    <span className="inline-flex items-center gap-1 rounded-full border border-zinc-700/80 bg-zinc-900 px-2 py-0.5 text-[11px] font-medium text-zinc-400">
                                                        <span aria-hidden="true" className="text-zinc-500">
                                                            &#9733;
                                                        </span>
                                                        <span>No Ratings yet</span>
                                                    </span>
                                                )}
                                                {selectedWorker.min_rate_kes !== null && (
                                                    <span className="rounded-full border border-rose-500/30 bg-rose-500/10 px-2 py-0.5 text-[11px] font-semibold text-rose-200">
                                                        From {formatKes(selectedWorker.min_rate_kes)}
                                                    </span>
                                                )}
                                            </div>
                                        </div>
                                    </div>

                                    {selectedWorker.services.length > 0 && (
                                        <div className="mt-2.5 rounded-xl border border-zinc-800/90 bg-zinc-900/70 p-2">
                                            <p className="mb-1.5 text-[10px] font-semibold tracking-wider text-zinc-400 uppercase">
                                                Services
                                            </p>
                                            <div className="flex flex-wrap gap-1.5">
                                                {selectedWorker.services.slice(0, 4).map((service) => (
                                                    <span
                                                        key={service.service_id}
                                                        className="inline-flex items-center gap-1 rounded-lg border border-zinc-800 bg-zinc-950/90 px-2 py-1 text-[11px]"
                                                    >
                                                        <span className="font-medium text-zinc-100">
                                                            {service.name}
                                                        </span>
                                                        <span className="font-semibold text-rose-300">
                                                            {formatKes(service.rate_kes)}
                                                        </span>
                                                    </span>
                                                ))}
                                                {selectedWorker.services.length > 4 && (
                                                    <span className="inline-flex items-center rounded-lg border border-zinc-800 bg-zinc-950/90 px-2 py-1 text-[11px] text-zinc-400">
                                                        +{selectedWorker.services.length - 4} more
                                                    </span>
                                                )}
                                            </div>
                                        </div>
                                    )}

                                    <div className="mt-3 flex items-center gap-2">
                                        <Link
                                            key={selectedWorker.worker_id}
                                            href={`/workers/${selectedWorker.worker_id}${profileQueryString}`}
                                            prefetch="mount"
                                            cacheFor={['15s', '60s']}
                                            className="flex min-h-[44px] flex-1 items-center justify-center rounded-xl border border-zinc-700 bg-zinc-900 px-3.5 py-2.5 text-sm font-semibold text-zinc-100 transition hover:border-zinc-600 hover:bg-zinc-800 hover:text-white"
                                        >
                                            View Profile
                                        </Link>

                                        {selectedWorker.poke_eligibility.can_poke ? (
                                            <button
                                                type="button"
                                                onClick={() => setPokeModalOpen(true)}
                                                className="inline-flex min-h-[44px] flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-xl bg-rose-500 px-3.5 py-2.5 text-sm font-semibold text-white shadow-lg shadow-rose-500/20 transition hover:bg-rose-400 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rose-300"
                                            >
                                                <svg
                                                    viewBox="0 0 24 24"
                                                    fill="currentColor"
                                                    aria-hidden="true"
                                                    className="h-4 w-4 shrink-0"
                                                >
                                                    <path d="M13 2 4.5 13.5H12L11 22l8.5-11.5H12L13 2Z" />
                                                </svg>
                                                <span>Poke</span>
                                            </button>
                                        ) : selectedWorker.poke_eligibility.existing_conversation_id !== null ? (
                                            <Link
                                                href={`/conversations/${selectedWorker.poke_eligibility.existing_conversation_id}`}
                                                prefetch={['hover', 'click']}
                                                cacheFor={['10s', '30s']}
                                                className="flex min-h-[44px] flex-1 items-center justify-center rounded-xl bg-rose-500 px-3.5 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400"
                                            >
                                                Open Chat
                                            </Link>
                                        ) : selectedWorker.poke_eligibility.pending_poke_id !== null ? (
                                            <Link
                                                href="/pokes"
                                                prefetch={['hover', 'click']}
                                                cacheFor={['10s', '30s']}
                                                className="flex min-h-[44px] flex-1 items-center justify-center rounded-xl border border-amber-400/40 bg-amber-400/10 px-3.5 py-2.5 text-sm font-semibold text-amber-200 transition hover:bg-amber-400/20"
                                            >
                                                Pending Poke
                                            </Link>
                                        ) : selectedWorker.poke_eligibility.code === 'decline_cooldown' ? (
                                            <span className="flex min-h-[44px] flex-1 items-center justify-center rounded-xl border border-zinc-700 bg-zinc-950/80 px-3.5 py-2.5 text-xs font-medium text-zinc-400">
                                                Cooldown
                                            </span>
                                        ) : null}
                                    </div>
                                </div>
                            </div>
                        )}
                    </div>
                ) : (
                    <section aria-label="Nearby Online Sex Workers" className="flex-1 px-3 py-4 sm:px-0">
                        {(livePhaseLabel || statusToast) && (
                            <div
                                role="status"
                                aria-live="polite"
                                className="mb-3 inline-flex items-center gap-2 rounded-full border border-zinc-800 bg-zinc-900/90 px-3 py-1.5 text-xs font-medium text-zinc-200"
                            >
                                <span
                                    aria-hidden="true"
                                    className={`h-2 w-2 rounded-full ${livePhaseLabel ? 'animate-pulse bg-rose-400' : 'bg-emerald-400'}`}
                                />
                                <span>{livePhaseLabel ?? statusToast?.message}</span>
                            </div>
                        )}

                        {isAreaScoped ? (
                            <div
                                role="region"
                                aria-label="Area filter"
                                className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rose-500/30 bg-zinc-900/85 px-3 py-2.5"
                            >
                                <div className="min-w-0 basis-full sm:basis-auto sm:flex-1">
                                    <p className="text-xs font-semibold text-white">
                                        Showing {displayedListResults.length}{' '}
                                        {displayedListResults.length === 1 ? 'Sex Worker' : 'Sex Workers'} in this area
                                    </p>
                                    <p className="mt-0.5 text-[11px] text-zinc-400">Ranked by distance &amp; ratings</p>
                                </div>
                                <div className="flex flex-wrap items-center gap-2">
                                    {displayedListResults.length < results.length && (
                                        <button
                                            type="button"
                                            onClick={() => setScopedWorkerIds(null)}
                                            className="min-h-[36px] cursor-pointer rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-1.5 text-xs font-medium text-zinc-100 transition hover:border-zinc-600 hover:bg-zinc-800 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rose-400"
                                        >
                                            Show all {results.length}
                                        </button>
                                    )}
                                    <button
                                        type="button"
                                        onClick={() => {
                                            setScopedWorkerIds(null);
                                            setViewMode('map');
                                        }}
                                        className="min-h-[36px] cursor-pointer rounded-lg border border-rose-500/40 bg-rose-500/15 px-3 py-1.5 text-xs font-semibold text-rose-200 transition hover:bg-rose-500/25 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rose-400"
                                    >
                                        Back to Map
                                    </button>
                                </div>
                            </div>
                        ) : isTruncated ? (
                            <div className="mb-3 rounded-xl border border-zinc-800/80 bg-zinc-900/70 px-3 py-2 text-xs leading-5 text-zinc-300">
                                Showing the top <span className="font-semibold text-white">{results.length}</span> of{' '}
                                <span className="font-semibold text-white">{effectiveTotalCount}</span> Online Sex
                                Workers, ranked by distance and ratings.
                            </div>
                        ) : (
                            <p className="mb-3 text-xs font-medium text-zinc-400">Ranked by distance &amp; ratings</p>
                        )}

                        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
                            {displayedListResults.map((card) => (
                                <Link
                                    key={card.worker_id}
                                    href={`/workers/${card.worker_id}${profileQueryString}`}
                                    prefetch={['hover', 'click']}
                                    cacheFor={['10s', '30s']}
                                    className="block overflow-hidden rounded-2xl border border-zinc-800/80 bg-zinc-900/60 transition hover:border-rose-500/50"
                                >
                                    <div className="relative aspect-[4/3] w-full bg-zinc-950">
                                        {card.cover_photo_url ? (
                                            <img
                                                src={card.cover_photo_url}
                                                alt={card.display_name}
                                                className="h-full w-full object-cover"
                                            />
                                        ) : (
                                            <div className="flex h-full w-full items-center justify-center text-xs text-zinc-500">
                                                No cover photo
                                            </div>
                                        )}
                                        <span className="absolute top-3 right-3 rounded-full border border-zinc-700/80 bg-zinc-950/90 px-2.5 py-1 text-xs font-medium text-zinc-100 backdrop-blur">
                                            {card.distance_label}
                                        </span>
                                        <span className="absolute top-3 left-3 rounded-full border border-emerald-500/40 bg-zinc-950/90 px-2.5 py-1 text-[11px] font-semibold text-emerald-300 backdrop-blur">
                                            Online
                                        </span>
                                    </div>

                                    <div className="space-y-2.5 p-4">
                                        <div className="flex items-start justify-between gap-3">
                                            <div className="min-w-0">
                                                <h2 className="truncate text-base font-semibold text-white">
                                                    {card.display_name}
                                                    {card.age > 0 ? `, ${card.age}` : ''}
                                                </h2>
                                                <div className="mt-1 flex flex-wrap items-center gap-1.5">
                                                    {card.rating_count > 0 && card.rating_average !== null ? (
                                                        <span className="inline-flex items-center gap-1 rounded-full border border-amber-400/35 bg-amber-400/12 px-2 py-0.5 text-[11px] font-semibold text-amber-200">
                                                            <span aria-hidden="true">&#9733;</span>
                                                            <span>{card.rating_average.toFixed(1)}</span>
                                                            <span className="font-normal text-amber-200/80">
                                                                ({card.rating_count})
                                                            </span>
                                                        </span>
                                                    ) : (
                                                        <span className="text-xs text-zinc-400">No Ratings yet</span>
                                                    )}
                                                </div>
                                            </div>

                                            {card.min_rate_kes !== null && (
                                                <span className="shrink-0 rounded-lg border border-rose-500/30 bg-rose-500/10 px-2.5 py-1 text-xs font-semibold text-rose-200">
                                                    From {formatKes(card.min_rate_kes)}
                                                </span>
                                            )}
                                        </div>

                                        {card.services.length > 0 && (
                                            <div className="flex flex-wrap gap-1.5">
                                                {card.services.map((service) => (
                                                    <span
                                                        key={service.service_id}
                                                        className="rounded-lg border border-zinc-800 bg-zinc-950 px-2 py-1 text-[11px] text-zinc-300"
                                                    >
                                                        {service.name} · {formatKes(service.rate_kes)}
                                                    </span>
                                                ))}
                                            </div>
                                        )}
                                    </div>
                                </Link>
                            ))}
                        </div>
                    </section>
                )}

                <LocationPermissionModal
                    open={pendingScan !== null}
                    reason="scan"
                    busy={scanPhase === 'locating'}
                    onConfirm={handleConfirmPermissionModal}
                    onCancel={() => setPendingScan(null)}
                />

                {selectedWorker && (
                    <PokeModal
                        open={pokeModalOpen && selectedWorker.poke_eligibility.can_poke}
                        workerId={selectedWorker.worker_id}
                        workerDisplayName={selectedWorker.display_name}
                        services={selectedWorker.services}
                        selectedServiceIds={pokeServiceIds}
                        onChangeSelectedServiceIds={setPokeServiceIds}
                        onClose={() => setPokeModalOpen(false)}
                    />
                )}
            </div>
        );
    }

    // State 3: No Results Found (Feedback State)
    if (hasLocation && results.length === 0) {
        return (
            <>
                <section
                    aria-label="Scan feedback"
                    className="rounded-2xl border border-zinc-800/80 bg-zinc-900/70 p-5"
                >
                    <div className="flex items-start gap-3">
                        <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl border border-zinc-700/80 bg-zinc-950 text-rose-400">
                            <svg
                                viewBox="0 0 24 24"
                                fill="none"
                                aria-hidden="true"
                                className="h-5 w-5"
                                stroke="currentColor"
                                strokeWidth={1.8}
                            >
                                <circle cx="12" cy="12" r="9" />
                                <path strokeLinecap="round" d="M12 8v4m0 4h.01" />
                            </svg>
                        </div>
                        <div className="min-w-0">
                            <p className="text-[11px] font-semibold tracking-wider text-rose-400 uppercase">
                                Scan Complete
                            </p>
                            <h1 className="mt-0.5 text-lg font-semibold tracking-tight text-white">
                                No Online Sex Workers found nearby
                            </h1>
                        </div>
                    </div>

                    <div className="mt-4 space-y-2 rounded-xl border border-zinc-800 bg-zinc-950/75 p-3.5 text-xs leading-5 text-zinc-300">
                        <p>
                            Scanned <span className="font-semibold text-white">within {filters.radius_km} km</span>
                            {activeServiceName ? (
                                <>
                                    {' '}
                                    for <span className="font-semibold text-white">{activeServiceName}</span>
                                </>
                            ) : null}
                            {filters.max_rate_kes !== null ? (
                                <>
                                    {' '}
                                    with max Rate{' '}
                                    <span className="font-semibold text-white">{formatKes(filters.max_rate_kes)}</span>
                                </>
                            ) : null}
                            {scannedClockTime ? <> · Scanned at {scannedClockTime}</> : null}.
                        </p>
                        {lastScanWasAuto && (
                            <p className="text-zinc-400">
                                This check was triggered by your hourly auto-refresh — no Sex Workers are currently
                                Online in this area.
                            </p>
                        )}
                    </div>

                    {livePhaseLabel && (
                        <div
                            role="status"
                            aria-live="polite"
                            className="mt-3 flex items-center gap-2 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs font-medium text-rose-200"
                        >
                            <svg
                                viewBox="0 0 24 24"
                                fill="none"
                                aria-hidden="true"
                                className="h-4 w-4 shrink-0 animate-spin"
                                stroke="currentColor"
                                strokeWidth={2}
                            >
                                <path strokeLinecap="round" d="M12 3a9 9 0 0 1 9 9" />
                                <circle cx="12" cy="12" r="9" className="opacity-25" />
                            </svg>
                            <span>{livePhaseLabel}</span>
                        </div>
                    )}

                    {(geoError || requestError) && (
                        <div
                            role="alert"
                            className="mt-3 space-y-2 rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 text-xs leading-5 text-amber-100"
                        >
                            <p className="font-semibold">
                                {geoError
                                    ? geoError.denied
                                        ? 'Location Permission Denied'
                                        : 'Location Unavailable'
                                    : 'Scan Failed'}
                            </p>
                            <p className="text-amber-200/90">{geoError ? geoError.message : requestError}</p>
                        </div>
                    )}

                    <div className="mt-4 flex flex-wrap gap-2">
                        {filters.radius_km < 25 && (
                            <button
                                type="button"
                                disabled={isBusy}
                                onClick={() => applyQuickFilterRecovery(25, serviceId, maxRateKes)}
                                className="min-h-[42px] cursor-pointer rounded-xl bg-rose-500 px-3.5 py-2 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                            >
                                Expand radius to 25 km
                            </button>
                        )}
                        {filters.service_id !== null && (
                            <button
                                type="button"
                                disabled={isBusy}
                                onClick={() => applyQuickFilterRecovery(filters.radius_km, '', maxRateKes)}
                                className="min-h-[42px] cursor-pointer rounded-xl border border-zinc-700 bg-zinc-900 px-3.5 py-2 text-xs font-semibold text-zinc-100 transition hover:border-zinc-600 hover:bg-zinc-800 disabled:opacity-60"
                            >
                                Show all Services
                            </button>
                        )}
                        {filters.max_rate_kes !== null && (
                            <button
                                type="button"
                                disabled={isBusy}
                                onClick={() => applyQuickFilterRecovery(filters.radius_km, serviceId, '')}
                                className="min-h-[42px] cursor-pointer rounded-xl border border-zinc-700 bg-zinc-900 px-3.5 py-2 text-xs font-semibold text-zinc-100 transition hover:border-zinc-600 hover:bg-zinc-800 disabled:opacity-60"
                            >
                                Remove max Rate limit
                            </button>
                        )}
                        {hasNonDefaultFilters && (
                            <button
                                type="button"
                                disabled={isBusy}
                                onClick={handleResetFilters}
                                className="min-h-[42px] cursor-pointer rounded-xl border border-zinc-700 bg-zinc-900 px-3.5 py-2 text-xs font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-60"
                            >
                                Reset all filters
                            </button>
                        )}
                        <button
                            type="button"
                            disabled={isBusy}
                            onClick={() => void handleScanTrigger(radiusKm, serviceId, maxRateKes)}
                            className={`min-h-[42px] cursor-pointer rounded-xl px-3.5 py-2 text-xs font-semibold transition disabled:opacity-60 ${
                                filters.radius_km >= 25
                                    ? 'bg-rose-500 text-white hover:bg-rose-400'
                                    : 'border border-zinc-700 bg-zinc-950 text-zinc-100 hover:border-zinc-600 hover:bg-zinc-900'
                            }`}
                        >
                            {isBusy ? 'Scanning…' : 'Refresh Scan'}
                        </button>
                    </div>
                </section>

                <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                    <h2 className="text-xs font-semibold tracking-wide text-zinc-300 uppercase">Adjust Scan Filters</h2>
                    <form onSubmit={handleFilterSubmit} className="mt-3 space-y-3">
                        <div className="space-y-1.5">
                            <div className="flex items-center justify-between text-xs">
                                <label htmlFor="scan-radius" className="font-medium text-zinc-300">
                                    Scan Radius
                                </label>
                                <span className="font-semibold text-rose-300">{radiusKm} km</span>
                            </div>
                            <input
                                id="scan-radius"
                                name="radius_km"
                                type="range"
                                min={1}
                                max={25}
                                step={1}
                                value={radiusKm}
                                onChange={(event) => setRadiusKm(Number(event.target.value))}
                                className="w-full accent-rose-500"
                            />
                            <div className="flex justify-between text-[11px] text-zinc-500">
                                <span>1 km</span>
                                <span>10 km</span>
                                <span>25 km</span>
                            </div>
                        </div>

                        <div className="grid grid-cols-2 gap-3">
                            <div className="space-y-1">
                                <label htmlFor="scan-service" className="block text-xs font-medium text-zinc-300">
                                    Service
                                </label>
                                <select
                                    id="scan-service"
                                    name="service_id"
                                    value={serviceId}
                                    onChange={(event) => setServiceId(event.target.value)}
                                    className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-white focus:border-rose-500 focus:outline-none"
                                >
                                    <option value="">All Services</option>
                                    {services.map((service) => (
                                        <option key={service.id} value={service.id}>
                                            {service.name}
                                        </option>
                                    ))}
                                </select>
                            </div>

                            <div className="space-y-1">
                                <label htmlFor="scan-max-rate" className="block text-xs font-medium text-zinc-300">
                                    Max Rate (KES)
                                </label>
                                <input
                                    id="scan-max-rate"
                                    name="max_rate_kes"
                                    type="number"
                                    inputMode="numeric"
                                    min={1}
                                    step={1}
                                    placeholder="Any"
                                    value={maxRateKes}
                                    onChange={(event) => setMaxRateKes(event.target.value)}
                                    className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                />
                            </div>
                        </div>

                        <button
                            type="submit"
                            disabled={isBusy}
                            className="min-h-[42px] w-full cursor-pointer rounded-xl bg-zinc-100 px-4 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-white disabled:opacity-60"
                        >
                            {isBusy ? 'Updating Scan…' : 'Apply Filters'}
                        </button>
                    </form>
                </section>

                <LocationPermissionModal
                    open={pendingScan !== null}
                    reason="scan"
                    busy={scanPhase === 'locating'}
                    onConfirm={handleConfirmPermissionModal}
                    onCancel={() => setPendingScan(null)}
                />
            </>
        );
    }

    // State 1: Pre-Scan (Idle)
    return (
        <>
            <form
                onSubmit={handleFilterSubmit}
                className="overflow-hidden rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4"
            >
                <div className="flex items-start justify-between gap-3">
                    <div>
                        <p className="text-xs font-medium tracking-widest text-rose-400 uppercase">Nearby Discovery</p>
                        <h1 className="mt-0.5 text-lg font-semibold tracking-tight text-white">
                            Scan Nearby Sex Workers
                        </h1>
                    </div>

                    <div className="flex shrink-0 items-center gap-2">
                        {(serviceId !== '' || maxRateKes !== '' || radiusKm !== 10) && (
                            <button
                                type="button"
                                onClick={handleResetFilters}
                                disabled={isBusy}
                                className="cursor-pointer rounded-lg border border-zinc-700 bg-zinc-900 px-2.5 py-1 text-[11px] font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white disabled:opacity-60"
                            >
                                Reset
                            </button>
                        )}
                        {locationReady ? (
                            <span
                                role="status"
                                className="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-emerald-500/30 bg-emerald-500/10 px-2.5 py-1 text-[11px] font-medium text-emerald-300"
                            >
                                <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
                                Location Ready
                            </span>
                        ) : isDenied ? (
                            <span className="inline-flex shrink-0 items-center gap-1.5 rounded-full border border-amber-500/30 bg-amber-500/10 px-2.5 py-1 text-[11px] font-medium text-amber-200">
                                <span className="h-1.5 w-1.5 rounded-full bg-amber-400" />
                                Location Blocked
                            </span>
                        ) : null}
                    </div>
                </div>

                <div className="mt-3.5 space-y-3 border-t border-zinc-800/80 pt-3.5">
                    <div className="space-y-1.5">
                        <div className="flex items-center justify-between text-xs">
                            <label htmlFor="scan-radius" className="font-medium text-zinc-300">
                                Scan Radius
                            </label>
                            <span className="font-semibold text-rose-300">{radiusKm} km</span>
                        </div>
                        <input
                            id="scan-radius"
                            name="radius_km"
                            type="range"
                            min={1}
                            max={25}
                            step={1}
                            value={radiusKm}
                            onChange={(event) => setRadiusKm(Number(event.target.value))}
                            className="w-full accent-rose-500"
                        />
                        <div className="flex justify-between text-[11px] text-zinc-500">
                            <span>1 km</span>
                            <span>10 km</span>
                            <span>25 km</span>
                        </div>
                    </div>

                    <div className="grid grid-cols-2 gap-3">
                        <div className="space-y-1">
                            <label htmlFor="scan-service" className="block text-xs font-medium text-zinc-300">
                                Service
                            </label>
                            <select
                                id="scan-service"
                                name="service_id"
                                value={serviceId}
                                onChange={(event) => setServiceId(event.target.value)}
                                className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-white focus:border-rose-500 focus:outline-none"
                            >
                                <option value="">All Services</option>
                                {services.map((service) => (
                                    <option key={service.id} value={service.id}>
                                        {service.name}
                                    </option>
                                ))}
                            </select>
                        </div>

                        <div className="space-y-1">
                            <label htmlFor="scan-max-rate" className="block text-xs font-medium text-zinc-300">
                                Max Rate (KES)
                            </label>
                            <input
                                id="scan-max-rate"
                                name="max_rate_kes"
                                type="number"
                                inputMode="numeric"
                                min={1}
                                step={1}
                                placeholder="Any"
                                value={maxRateKes}
                                onChange={(event) => setMaxRateKes(event.target.value)}
                                className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                            />
                        </div>
                    </div>
                </div>

                <div className="relative mt-8 flex flex-col items-center justify-center px-2 pb-3 text-center">
                    <div className="relative mx-auto inline-flex items-center justify-center">
                        {!isBusy && (
                            <>
                                <span
                                    aria-hidden="true"
                                    className="mpoko-scan-pulse-ring pointer-events-none absolute -inset-2 rounded-full border border-rose-500/50 bg-rose-500/15"
                                />
                                <span
                                    aria-hidden="true"
                                    className="mpoko-scan-pulse-ring-delayed pointer-events-none absolute -inset-2 rounded-full border border-rose-400/40"
                                />
                            </>
                        )}

                        <button
                            type="submit"
                            disabled={isBusy}
                            className={`relative inline-flex min-h-[52px] cursor-pointer items-center gap-2.5 rounded-full bg-gradient-to-r from-rose-500 via-rose-500 to-pink-600 px-7 py-3.5 text-sm font-semibold text-white transition hover:from-rose-400 hover:to-pink-500 focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-300 focus-visible:ring-offset-2 focus-visible:ring-offset-zinc-950 disabled:cursor-wait disabled:opacity-75 ${
                                isBusy ? '' : 'mpoko-scan-pulse-button'
                            }`}
                        >
                            <span className="relative flex h-5 w-5 items-center justify-center">
                                {isBusy ? (
                                    <svg
                                        viewBox="0 0 24 24"
                                        fill="none"
                                        aria-hidden="true"
                                        className="h-5 w-5 animate-spin"
                                        stroke="currentColor"
                                        strokeWidth={2}
                                    >
                                        <path strokeLinecap="round" d="M12 3a9 9 0 0 1 9 9" />
                                        <circle cx="12" cy="12" r="9" className="opacity-25" />
                                    </svg>
                                ) : (
                                    <svg
                                        viewBox="0 0 24 24"
                                        fill="none"
                                        aria-hidden="true"
                                        className="h-5 w-5"
                                        stroke="currentColor"
                                        strokeWidth={1.9}
                                    >
                                        <circle cx="12" cy="12" r="3" fill="currentColor" />
                                        <path
                                            strokeLinecap="round"
                                            d="M7.5 16.5a6.5 6.5 0 0 1 0-9m9 0a6.5 6.5 0 0 1 0 9M4.75 19.25a10.25 10.25 0 0 1 0-14.5m14.5 0a10.25 10.25 0 0 1 0 14.5"
                                        />
                                    </svg>
                                )}
                            </span>
                            <span>{livePhaseLabel ?? 'Scan Local Area'}</span>
                        </button>
                    </div>

                    {livePhaseLabel ? (
                        <p role="status" aria-live="polite" className="mt-4 text-xs font-medium text-rose-200">
                            {livePhaseLabel}
                        </p>
                    ) : (
                        <p className="mt-4 max-w-xs text-xs leading-5 text-zinc-300">
                            Discover verified Online Sex Workers within {radiusKm} km — approximate ~750 m zones only,
                            never exact GPS pins.
                        </p>
                    )}

                    {geoError && (
                        <div
                            role="alert"
                            className="mt-5 w-full space-y-2 rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 text-left text-xs leading-5 text-amber-100"
                        >
                            <p className="font-semibold">
                                {geoError.denied ? 'Location Permission Denied' : 'Location Unavailable'}
                            </p>
                            <p className="text-amber-200/90">{geoError.message}</p>
                            {geoError.denied && (
                                <ol className="list-decimal space-y-1 pl-4 text-[11px] text-amber-200/85">
                                    <li>
                                        Open your browser&apos;s site settings (lock or tune icon in the address bar).
                                    </li>
                                    <li>Change Location access for Mpoko to Allow.</li>
                                    <li>Tap Retry Location below to run your Scan.</li>
                                </ol>
                            )}
                            <button
                                type="button"
                                onClick={() => requestLocationAndScan(radiusKm, serviceId, maxRateKes, 'manual')}
                                disabled={isBusy}
                                className="min-h-[38px] cursor-pointer rounded-lg bg-amber-400 px-3 py-1.5 text-xs font-semibold text-zinc-950 transition hover:bg-amber-300 disabled:opacity-60"
                            >
                                {scanPhase === 'locating' ? 'Getting your location…' : 'Retry Location'}
                            </button>
                        </div>
                    )}

                    {requestError && (
                        <div
                            role="alert"
                            className="mt-5 w-full space-y-2 rounded-xl border border-rose-500/30 bg-rose-500/10 p-3 text-left text-xs leading-5 text-rose-100"
                        >
                            <p className="font-semibold">Scan Failed</p>
                            <p className="text-rose-200/90">{requestError}</p>
                            <button
                                type="button"
                                onClick={() => void handleScanTrigger(radiusKm, serviceId, maxRateKes)}
                                disabled={isBusy}
                                className="min-h-[38px] cursor-pointer rounded-lg bg-rose-500 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                            >
                                Try Again
                            </button>
                        </div>
                    )}
                </div>
            </form>

            <LocationPermissionModal
                open={pendingScan !== null}
                reason="scan"
                busy={scanPhase === 'locating'}
                onConfirm={handleConfirmPermissionModal}
                onCancel={() => setPendingScan(null)}
            />
        </>
    );
}
