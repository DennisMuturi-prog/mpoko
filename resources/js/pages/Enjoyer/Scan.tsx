import { Link, router } from '@inertiajs/react';
import { type FormEvent, useCallback, useEffect, useRef, useState } from 'react';

import { FuzzyScanMap } from '@/components/FuzzyScanMap';
import { AppShell } from '@/layouts/AppShell';
import type { ScanFilters, ScanResultCard, Service } from '@/types/mpoko';

interface Props {
    services: Service[];
    results: ScanResultCard[];
    hasLocation: boolean;
    filters: ScanFilters;
}

type GeoErrorState = {
    denied: boolean;
    message: string;
} | null;

function formatKes(amount: number): string {
    return `KES ${amount.toLocaleString('en-KE')}`;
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

function describeGeolocationError(err: GeolocationPositionError): { denied: boolean; message: string } {
    if (err.code === err.PERMISSION_DENIED) {
        return {
            denied: true,
            message: 'Location access was denied. Enable location permission to run a nearby Scan.',
        };
    }
    if (err.code === err.TIMEOUT) {
        return {
            denied: false,
            message: 'Location request timed out. Check your GPS signal and try scanning again.',
        };
    }

    return {
        denied: false,
        message: 'Could not read your current location. Make sure location services are enabled and try again.',
    };
}

export default function Scan({ services, results, hasLocation, filters }: Props) {
    const [radiusKm, setRadiusKm] = useState<number>(filters.radius_km);
    const [serviceId, setServiceId] = useState<string>(filters.service_id ? String(filters.service_id) : '');
    const [maxRateKes, setMaxRateKes] = useState<string>(filters.max_rate_kes ? String(filters.max_rate_kes) : '');
    const [locating, setLocating] = useState(false);
    const [scanning, setScanning] = useState(false);
    const [geoError, setGeoError] = useState<GeoErrorState>(null);
    const autoRequestedRef = useRef(false);

    useEffect(() => {
        setRadiusKm(filters.radius_km);
        setServiceId(filters.service_id ? String(filters.service_id) : '');
        setMaxRateKes(filters.max_rate_kes ? String(filters.max_rate_kes) : '');
    }, [filters.radius_km, filters.service_id, filters.max_rate_kes]);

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
                    setGeoError(describeGeolocationError(error));
                },
                { enableHighAccuracy: false, timeout: 15000, maximumAge: 60000 },
            );
        },
        [executeScan],
    );

    useEffect(() => {
        if (hasLocation || autoRequestedRef.current) {
            return;
        }
        autoRequestedRef.current = true;
        requestLocationAndScan(filters.radius_km, serviceId, maxRateKes);
    }, [hasLocation, filters.radius_km, serviceId, maxRateKes, requestLocationAndScan]);

    function handleFilterSubmit(event: FormEvent<HTMLFormElement>) {
        event.preventDefault();
        if (filters.lat !== null && filters.lng !== null) {
            executeScan(filters.lat, filters.lng, radiusKm, serviceId, maxRateKes);
            return;
        }

        requestLocationAndScan(radiusKm, serviceId, maxRateKes);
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
                    <button
                        type="button"
                        onClick={() => requestLocationAndScan(radiusKm, serviceId, maxRateKes)}
                        disabled={locating || scanning}
                        className="shrink-0 rounded-xl bg-rose-500 px-3 py-2 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                    >
                        {locating ? 'Locating...' : scanning ? 'Scanning...' : 'Use My Location'}
                    </button>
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
                            disabled={locating || scanning}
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
                            disabled={locating || scanning}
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
                        <p className="text-sm font-medium text-zinc-200">Share your location to run a Scan</p>
                        <p className="mt-1 text-xs leading-5 text-zinc-400">
                            Tap &ldquo;Use My Location&rdquo; above to discover verified Online Sex Workers sorted
                            nearest-first by approximate distance.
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
        </AppShell>
    );
}
