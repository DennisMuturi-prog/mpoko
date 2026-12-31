import { router } from '@inertiajs/react';
import type * as Leaflet from 'leaflet';
import { useEffect, useRef } from 'react';

import type { ScanResultCard } from '@/types/mpoko';

interface FuzzyScanMapProps {
    centerLat: number;
    centerLng: number;
    radiusKm: number;
    results: ScanResultCard[];
    profileQueryString: string;
}

function escapeHtml(text: string): string {
    return text
        .replaceAll('&', '&amp;')
        .replaceAll('<', '&lt;')
        .replaceAll('>', '&gt;')
        .replaceAll('"', '&quot;')
        .replaceAll("'", '&#39;');
}

function formatKes(amount: number): string {
    return `KES ${amount.toLocaleString('en-KE')}`;
}

export function FuzzyScanMap({ centerLat, centerLng, radiusKm, results, profileQueryString }: FuzzyScanMapProps) {
    const containerRef = useRef<HTMLDivElement | null>(null);
    const mapRef = useRef<Leaflet.Map | null>(null);
    const layerGroupRef = useRef<Leaflet.LayerGroup | null>(null);

    useEffect(() => {
        if (typeof window === 'undefined' || !containerRef.current) {
            return;
        }

        let cancelled = false;

        async function renderMap() {
            const L = await import('leaflet');
            if (cancelled || !containerRef.current) {
                return;
            }

            if (!mapRef.current) {
                const map = L.map(containerRef.current, {
                    zoomControl: true,
                    attributionControl: true,
                }).setView([centerLat, centerLng], 12);

                L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
                    maxZoom: 18,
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

            // Search radius boundary centered on the Sex Enjoyer's current Scan origin.
            const searchArea = L.circle([centerLat, centerLng], {
                radius: radiusKm * 1000,
                color: '#71717a',
                weight: 1,
                dashArray: '4 4',
                fillColor: '#27272a',
                fillOpacity: 0.08,
                interactive: false,
            });
            searchArea.addTo(group);

            // Render translucent fuzzy zones only—never exact GPS pins for Sex Workers.
            results.forEach((result) => {
                const profileHref = `/workers/${result.worker_id}${profileQueryString}`;
                const minRateText =
                    result.min_rate_kes !== null
                        ? `<div style="margin-top:2px;color:#3f3f46;font-size:12px;">From ${escapeHtml(formatKes(result.min_rate_kes))}</div>`
                        : '';

                const popupHtml = `
                    <div style="min-width:155px;font-family:inherit;">
                        <div style="font-weight:600;color:#18181b;font-size:13px;">${escapeHtml(result.display_name)}, ${result.age}</div>
                        <div style="margin-top:2px;color:#52525b;font-size:12px;">${escapeHtml(result.distance_label)}</div>
                        ${minRateText}
                        <a href="${escapeHtml(profileHref)}" data-inertia-profile="${escapeHtml(profileHref)}" style="display:inline-block;margin-top:8px;padding:4px 10px;border-radius:6px;background:#f43f5e;color:#ffffff;font-size:12px;font-weight:600;text-decoration:none;">
                            View Profile
                        </a>
                    </div>
                `;

                const zone = L.circle([result.zone_lat, result.zone_lng], {
                    radius: result.zone_radius_m,
                    color: '#f43f5e',
                    weight: 1.5,
                    opacity: 0.75,
                    fillColor: '#fb7185',
                    fillOpacity: 0.28,
                });

                zone.bindPopup(popupHtml);
                zone.on('popupopen', (event) => {
                    const popupEl = event.popup.getElement();
                    const link = popupEl?.querySelector<HTMLAnchorElement>('a[data-inertia-profile]');
                    if (!link) {
                        return;
                    }
                    link.onclick = (clickEvent) => {
                        clickEvent.preventDefault();
                        router.visit(profileHref);
                    };
                });

                zone.addTo(group);
            });

            map.fitBounds(searchArea.getBounds(), { padding: [16, 16], maxZoom: 13 });
        }

        void renderMap();

        return () => {
            cancelled = true;
        };
    }, [centerLat, centerLng, radiusKm, results, profileQueryString]);

    useEffect(() => {
        return () => {
            mapRef.current?.remove();
            mapRef.current = null;
            layerGroupRef.current = null;
        };
    }, []);

    return (
        <div className="space-y-2">
            <div
                ref={containerRef}
                aria-label="Fuzzy Scan overview map"
                className="z-0 h-64 w-full overflow-hidden rounded-xl border border-zinc-800 bg-zinc-950"
            />
            <p className="text-[11px] leading-4 text-zinc-400">
                Shaded circles show approximate zones (~750 m radius). Exact Sex Worker coordinates are never shared in
                Scans.
            </p>
        </div>
    );
}
