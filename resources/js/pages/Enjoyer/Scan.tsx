import { Link, router } from '@inertiajs/react';
import { type FormEvent, useCallback, useEffect, useRef, useState } from 'react';

import { FuzzyScanMap } from '@/components/FuzzyScanMap';
import { LocationPermissionModal } from '@/components/LocationPermissionModal';
import { AppShell } from '@/layouts/AppShell';
import { formatKes } from '@/lib/format';
import { describeGeolocationError, type GeolocationErrorInfo, useLocationPermission } from '@/lib/geolocation';
import type { ScanFilters, ScanResultCard, Service } from '@/types/mpoko';

interface Props {
    services: Service[];
    results: ScanResultCard[];
    hasLocation: boolean;
    filters: ScanFilters;
}

type GeoErrorState = GeolocationErrorInfo | null;

interface PendingScanRequest {
    radiusKm: number;
    serviceId: string;
    maxRateKes: string;
}

function buildQueryParams(
    lat: number,
    lng: number,
    radiusKm: number,
    serviceId: string,
    maxRateKes: string,
): Record<string, string | number> {
    const params: Record<string, string | number> = {
        lat: Number(lat.toFixed(6)),
        lng: Number(lng.toFixed(6)),
        radius_km: radiusKm,
    };

    if (serviceId !== '') {
        params.service_id = serviceId;
    }

    const trimmedRate = maxRateKes.trim();
    if (trimmedRate !== '') {
        params.max_rate_kes = trimmedRate;
    }

    return params;
}

function buildProfileQueryString(filters: ScanFilters): string {
    const search = new URLSearchParams();
    if (filters.lat !== null && filters.lng !== null) {
        search.set('lat', filters.lat.toFixed(6));
        search.set('lng', filters.lng.toFixed(6));
    }
    search.set('radius_km', String(filters.radius_km));
    if (filters.service_id !== null) {
        search.set('service_id', String(filters.service_id));
    }
    if (filters.max_rate_kes !== null) {
        search.set('max_rate_kes', String(filters.max_rate_kes));
    }

    const encoded = search.toString();
    return encoded ? `?${encoded}` : '';
}

export default function Scan({ services, results, hasLocation, filters }: Props) {
    const [radiusKm, setRadiusKm] = useState<number>(filters.radius_km);
    const [serviceId, setServiceId] = useState<string>(filters.service_id ? String(filters.service_id) : '');
    const [maxRateKes, setMaxRateKes] = useState<string>(filters.max_rate_kes ? String(filters.max_rate_kes) : '');
    const [locating, setLocating] = useState(false);
    const [scanning, setScanning] = useState(false);
    const [geoError, setGeoError] = useState<GeoErrorState>(null);
    const [pendingScan, setPendingScan] = useState<PendingScanRequest | null>(null);
    const [showFloatingScan, setShowFloatingScan] = useState(false);
    const autoRequestedRef = useRef(false);
    const heroScanRef = useRef<HTMLDivElement | null>(null);

    const { permissionState, isGranted, isDenied, markGranted, markDenied, checkPermissionNow } =
        useLocationPermission();

    useEffect(() => {
        setRadiusKm(filters.radius_km);
        setServiceId(filters.service_id ? String(filters.service_id) : '');
        setMaxRateKes(filters.max_rate_kes ? String(filters.max_rate_kes) : '');
    }, [filters.radius_km, filters.service_id, filters.max_rate_kes]);

    useEffect(() => {
        const heroEl = heroScanRef.current;
        if (!heroEl || typeof IntersectionObserver === 'undefined') {
            return;
        }

        const observer = new IntersectionObserver(
            (entries) => {
                const entry = entries[0];
                if (entry) {
                    setShowFloatingScan(!entry.isIntersecting);
                }
            },
            { threshold: 0.15 },
        );

        observer.observe(heroEl);
        return () => observer.disconnect();
    }, []);

    const executeScan = useCallback(
        (lat: number, lng: number, nextRadius: number, nextServiceId: string, nextMaxRate: string) => {
            setScanning(true);
            router.get('/scan', buildQueryParams(lat, lng, nextRadius, nextServiceId, nextMaxRate), {
                only: ['results', 'hasLocation', 'filters'],
                preserveState: true,
                preserveScroll: true,
                replace: true,
                onFinish: () => setScanning(false),
            });
        },
        [],
    );

    const requestLocationAndScan = useCallback(
        (nextRadius: number, nextServiceId: string, nextMaxRate: string) => {
            setGeoError(null);

            if (typeof window === 'undefined' || !('geolocation' in navigator)) {
                setGeoError({
                    denied: false,
                    message: 'Your browser does not support Geolocation, which is required to run a nearby Scan.',
                });
                return;
            }

            setLocating(true);
            navigator.geolocation.getCurrentPosition(
                (position) => {
                    setLocating(false);
                    markGranted();
                    executeScan(
                        position.coords.latitude,
                        position.coords.longitude,
                        nextRadius,
                        nextServiceId,
                        nextMaxRate,
                    );
                },
                (error) => {
                    setLocating(false);
                    const described = describeGeolocationError(error, 'scan');
                    if (described.denied) {
                        markDenied();
                    }
                    setGeoError(described);
                },
                { enableHighAccuracy: false, timeout: 15000, maximumAge: 60000 },
            );
        },
        [executeScan, markDenied, markGranted],
    );

    // Only auto-scan on load when location permission has ALREADY been granted.
    // Otherwise wait until the user taps Scan so we can explain why location is needed first.
    useEffect(() => {
        if (hasLocation || autoRequestedRef.current || permissionState !== 'granted') {
            return;
        }
        autoRequestedRef.current = true;
        requestLocationAndScan(filters.radius_km, serviceId, maxRateKes);
    }, [hasLocation, permissionState, filters.radius_km, serviceId, maxRateKes, requestLocationAndScan]);

    async function handleScanTrigger(nextRadius: number, nextServiceId: string, nextMaxRate: string) {
        if (locating || scanning) {
            return;
        }

        const currentPermission = await checkPermissionNow();
        if (currentPermission === 'granted') {
            requestLocationAndScan(nextRadius, nextServiceId, nextMaxRate);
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
        requestLocationAndScan(target.radiusKm, target.serviceId, target.maxRateKes);
    }

    function handleFilterSubmit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (filters.lat !== null && filters.lng !== null) {
            executeScan(filters.lat, filters.lng, radiusKm, serviceId, maxRateKes);
            return;
        }

        void handleScanTrigger(radiusKm, serviceId, maxRateKes);
    }

    function handleClearFilters() {
        setRadiusKm(10);
        setServiceId('');
        setMaxRateKes('');
        if (filters.lat !== null && filters.lng !== null) {
            executeScan(filters.lat, filters.lng, 10, '', '');
        }
    }

    const profileQueryString = buildProfileQueryString(filters);
    const locationReady = isGranted || hasLocation;
    const isBusy = locating || scanning;

    return (
        <AppShell title="Scan">
            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex items-start justify-between gap-3">
                    <div>
                        <p className="text-xs font-medium tracking-widest text-rose-400 uppercase">Nearby Discovery</p>
                        <h1 className="mt-0.5 text-lg font-semibold tracking-tight text-white">
                            Scan Nearby Sex Workers
                        </h1>
                    </div>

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

                <div
                    ref={heroScanRef}
                    className="relative mt-4 overflow-hidden rounded-2xl border border-rose-500/25 bg-gradient-to-b from-rose-500/10 via-zinc-950/90 to-zinc-950 px-4 py-5 text-center"
                >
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
                            type="button"
                            onClick={() => void handleScanTrigger(radiusKm, serviceId, maxRateKes)}
                            disabled={isBusy}
                            className={`relative inline-flex cursor-pointer items-center gap-2.5 rounded-full bg-gradient-to-r from-rose-500 via-rose-500 to-pink-600 px-6 py-3.5 text-sm font-semibold text-white transition hover:from-rose-400 hover:to-pink-500 focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-300 focus-visible:ring-offset-2 focus-visible:ring-offset-zinc-950 disabled:cursor-wait disabled:opacity-75 ${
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
                            <span>
                                {locating ? 'Locating You...' : scanning ? 'Scanning Local Area...' : 'Scan Local Area'}
                            </span>
                        </button>
                    </div>

                    <p className="mt-3 text-xs text-zinc-300">
                        {hasLocation
                            ? `Tap to refresh verified Online Sex Workers within ${radiusKm} km of you.`
                            : `Discover verified Online Sex Workers nearby within ${radiusKm} km — approximate distance only.`}
                    </p>
                </div>

                {geoError && (
                    <div
                        role="alert"
                        className="mt-4 space-y-2 rounded-xl border border-amber-500/30 bg-amber-500/10 p-3 text-xs leading-5 text-amber-100"
                    >
                        <p className="font-semibold">
                            {geoError.denied ? 'Location Permission Denied' : 'Location Unavailable'}
                        </p>
                        <p className="text-amber-200/90">{geoError.message}</p>
                        {geoError.denied && (
                            <ol className="list-decimal space-y-1 pl-4 text-[11px] text-amber-200/85">
                                <li>Open your browser&apos;s site settings (lock or tune icon in the address bar).</li>
                                <li>Change Location access for Mpoko to Allow.</li>
                                <li>Tap Retry Location below to run your Scan.</li>
                            </ol>
                        )}
                        <button
                            type="button"
                            onClick={() => requestLocationAndScan(radiusKm, serviceId, maxRateKes)}
                            disabled={isBusy}
                            className="rounded-lg bg-amber-400 px-3 py-1.5 text-xs font-semibold text-zinc-950 transition hover:bg-amber-300 disabled:opacity-60"
                        >
                            {locating ? 'Requesting Location...' : 'Retry Location'}
                        </button>
                    </div>
                )}

                <form onSubmit={handleFilterSubmit} className="mt-4 space-y-3 border-t border-zinc-800 pt-4">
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
                                step={100}
                                placeholder="Any"
                                value={maxRateKes}
                                onChange={(event) => setMaxRateKes(event.target.value)}
                                className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-xs text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                            />
                        </div>
                    </div>

                    <div className="flex items-center gap-2">
                        <button
                            type="submit"
                            disabled={isBusy}
                            className="flex-1 rounded-xl bg-zinc-100 px-4 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-white disabled:opacity-60"
                        >
                            {scanning ? 'Updating Scan...' : hasLocation ? 'Apply Filters' : 'Scan Nearby'}
                        </button>
                        {(serviceId !== '' || maxRateKes !== '' || radiusKm !== 10) && (
                            <button
                                type="button"
                                onClick={handleClearFilters}
                                className="rounded-xl border border-zinc-700 bg-zinc-900 px-3 py-2 text-xs font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white"
                            >
                                Reset
                            </button>
                        )}
                    </div>
                </form>
            </section>

            {hasLocation && filters.lat !== null && filters.lng !== null && (
                <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                    <div className="mb-3 flex items-center justify-between">
                        <h2 className="text-xs font-semibold tracking-wide text-zinc-300 uppercase">
                            Approximate Zone Map
                        </h2>
                        <span className="text-xs text-zinc-400">
                            {results.length} {results.length === 1 ? 'Sex Worker' : 'Sex Workers'} Online
                        </span>
                    </div>
                    <FuzzyScanMap
                        centerLat={filters.lat}
                        centerLng={filters.lng}
                        radiusKm={filters.radius_km}
                        results={results}
                        profileQueryString={profileQueryString}
                    />
                </section>
            )}

            <section className="space-y-3">
                {!hasLocation ? (
                    <div className="rounded-2xl border border-dashed border-zinc-800 bg-zinc-900/40 p-6 text-center">
                        <p className="text-sm font-medium text-zinc-200">Ready to explore your local area?</p>
                        <p className="mt-1 text-xs leading-5 text-zinc-400">
                            Tap <span className="font-semibold text-rose-300">Scan Local Area</span> above to discover
                            verified Online Sex Workers sorted nearest-first by approximate distance.
                        </p>
                    </div>
                ) : results.length === 0 ? (
                    <div className="rounded-2xl border border-dashed border-zinc-800 bg-zinc-900/40 p-6 text-center">
                        <p className="text-sm font-medium text-zinc-200">No Online Sex Workers found nearby</p>
                        <p className="mt-1 text-xs leading-5 text-zinc-400">
                            Try increasing your Scan radius up to 25 km or clearing your Service and max Rate filters.
                        </p>
                    </div>
                ) : (
                    results.map((card) => (
                        <Link
                            key={card.worker_id}
                            href={`/workers/${card.worker_id}${profileQueryString}`}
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
                                    <div>
                                        <h3 className="text-base font-semibold text-white">
                                            {card.display_name}
                                            {card.age > 0 ? `, ${card.age}` : ''}
                                        </h3>
                                        <p className="mt-0.5 text-xs text-zinc-400">
                                            {card.rating_count > 0 && card.rating_average !== null
                                                ? `★ ${card.rating_average.toFixed(1)} (${card.rating_count} ${card.rating_count === 1 ? 'Rating' : 'Ratings'})`
                                                : 'No Ratings yet'}
                                        </p>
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
                    ))
                )}
            </section>

            {showFloatingScan && (
                <div className="pointer-events-none fixed inset-x-0 bottom-20 z-20 flex justify-center px-4">
                    <button
                        type="button"
                        onClick={() => void handleScanTrigger(radiusKm, serviceId, maxRateKes)}
                        disabled={isBusy}
                        aria-label="Scan local area now"
                        className={`pointer-events-auto inline-flex cursor-pointer items-center gap-2 rounded-full border border-rose-400/40 bg-gradient-to-r from-rose-500 to-pink-600 px-5 py-2.5 text-xs font-semibold text-white transition hover:from-rose-400 hover:to-pink-500 disabled:cursor-wait disabled:opacity-75 ${
                            isBusy ? '' : 'mpoko-scan-pulse-button'
                        }`}
                    >
                        <span className="h-2 w-2 rounded-full bg-white" />
                        <span>{isBusy ? 'Scanning...' : 'Scan Local Area'}</span>
                    </button>
                </div>
            )}

            <LocationPermissionModal
                open={pendingScan !== null}
                reason="scan"
                busy={locating}
                onConfirm={handleConfirmPermissionModal}
                onCancel={() => setPendingScan(null)}
            />
        </AppShell>
    );
}
