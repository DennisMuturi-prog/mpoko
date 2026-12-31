import type * as Leaflet from 'leaflet';
import { useEffect, useRef } from 'react';

interface LinkUpNavigationMapProps {
    liveLat: number | null;
    liveLng: number | null;
    liveUpdatedAt: string | null;
    fallbackPinLat: number | null;
    fallbackPinLng: number | null;
}

function formatUpdatedTime(iso: string | null): string | null {
    if (!iso) {
        return null;
    }

    const parsed = new Date(iso);
    if (Number.isNaN(parsed.getTime())) {
        return null;
    }

    return parsed.toLocaleTimeString('en-KE', {
        hour: '2-digit',
        minute: '2-digit',
        second: '2-digit',
    });
}

export function LinkUpNavigationMap({
    liveLat,
    liveLng,
    liveUpdatedAt,
    fallbackPinLat,
    fallbackPinLng,
}: LinkUpNavigationMapProps) {
    const containerRef = useRef<HTMLDivElement | null>(null);
    const mapRef = useRef<Leaflet.Map | null>(null);
    const layerGroupRef = useRef<Leaflet.LayerGroup | null>(null);

    const hasLive = liveLat !== null && liveLng !== null;
    const hasFallback = fallbackPinLat !== null && fallbackPinLng !== null;

    const targetLat = hasLive ? liveLat : fallbackPinLat;
    const targetLng = hasLive ? liveLng : fallbackPinLng;

    useEffect(() => {
        if (typeof window === 'undefined' || !containerRef.current || targetLat === null || targetLng === null) {
            return;
        }

        let cancelled = false;

        async function renderMap() {
            const L = await import('leaflet');
            if (cancelled || !containerRef.current || targetLat === null || targetLng === null) {
                return;
            }

            if (!mapRef.current) {
                const map = L.map(containerRef.current, {
                    zoomControl: true,
                    attributionControl: true,
                }).setView([targetLat, targetLng], 16);

                L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
                    maxZoom: 19,
                    attribution: '&copy; OpenStreetMap contributors',
                }).addTo(map);

                layerGroupRef.current = L.layerGroup().addTo(map);
                mapRef.current = map;
            }

            const map = mapRef.current;
            const group = layerGroupRef.current;
            if (!map || !group) {
                return;
            }

            group.clearLayers();

            const boundsPoints: [number, number][] = [];

            if (hasFallback && fallbackPinLat !== null && fallbackPinLng !== null) {
                const pinIcon = L.divIcon({
                    className: 'mpoko-fallback-pin',
                    html: '<div style="width:18px;height:18px;border-radius:9999px;background:#f59e0b;border:3px solid #ffffff;box-shadow:0 2px 8px rgba(0,0,0,0.5);"></div>',
                    iconSize: [18, 18],
                    iconAnchor: [9, 9],
                });

                const pinMarker = L.marker([fallbackPinLat, fallbackPinLng], { icon: pinIcon });
                pinMarker.bindTooltip('Static Meeting-Point Pin', { direction: 'top', offset: [0, -10] });
                pinMarker.addTo(group);
                boundsPoints.push([fallbackPinLat, fallbackPinLng]);
            }

            if (hasLive && liveLat !== null && liveLng !== null) {
                const liveIcon = L.divIcon({
                    className: 'mpoko-live-pin',
                    html: '<div style="width:20px;height:20px;border-radius:9999px;background:#10b981;border:3px solid #ffffff;box-shadow:0 0 0 6px rgba(16,185,129,0.28),0 2px 8px rgba(0,0,0,0.5);"></div>',
                    iconSize: [20, 20],
                    iconAnchor: [10, 10],
                });

                const liveMarker = L.marker([liveLat, liveLng], { icon: liveIcon });
                liveMarker.bindTooltip('Sex Enjoyer Live Location', { direction: 'top', offset: [0, -10] });
                liveMarker.addTo(group);
                boundsPoints.push([liveLat, liveLng]);
            }

            if (boundsPoints.length === 2) {
                map.fitBounds(L.latLngBounds(boundsPoints), { padding: [36, 36], maxZoom: 16 });
            } else {
                map.setView([targetLat, targetLng], Math.max(map.getZoom(), 16));
            }
        }

        void renderMap();

        return () => {
            cancelled = true;
        };
    }, [hasLive, hasFallback, liveLat, liveLng, fallbackPinLat, fallbackPinLng, targetLat, targetLng]);

    useEffect(() => {
        return () => {
            mapRef.current?.remove();
            mapRef.current = null;
            layerGroupRef.current = null;
        };
    }, []);

    if (targetLat === null || targetLng === null) {
        return null;
    }

    const updatedLabel = formatUpdatedTime(liveUpdatedAt);
    const googleMapsHref = `https://www.google.com/maps/dir/?api=1&destination=${targetLat},${targetLng}`;

    const modeBadge = hasLive ? (hasFallback ? 'Live GPS + Static Pin' : 'Live GPS') : 'Static Meeting-Point Pin';

    return (
        <div className="space-y-3 rounded-xl border border-emerald-500/30 bg-zinc-950/90 p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                    <span
                        className={`inline-block h-2 w-2 rounded-full ${hasLive ? 'bg-emerald-400' : 'bg-amber-400'}`}
                    />
                    <span className="text-xs font-semibold text-white">{modeBadge}</span>
                </div>
                {updatedLabel && <span className="text-[11px] text-zinc-400">Updated {updatedLabel}</span>}
            </div>

            <div
                ref={containerRef}
                aria-label="Link-Up navigation map"
                className="z-0 h-64 w-full overflow-hidden rounded-xl border border-zinc-800 bg-zinc-950"
            />

            <a
                href={googleMapsHref}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-emerald-500 px-4 py-2.5 text-xs font-semibold text-zinc-950 transition hover:bg-emerald-400"
            >
                Open in Google Maps
            </a>

            <p className="text-[11px] leading-4 text-zinc-400">
                Location sharing is ephemeral and stops permanently when you mark Arrived, cancel the Link-Up, Block, or
                after 2 hours.
            </p>
        </div>
    );
}
