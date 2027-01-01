import type * as Leaflet from 'leaflet';
import { useCallback, useEffect, useRef, useState } from 'react';

import type { SavedScanMapViewport } from '@/lib/scanState';
import type { ScanResultCard } from '@/types/mpoko';

export interface FuzzyScanMapProps {
    scanKey: string;
    centerLat: number;
    centerLng: number;
    radiusKm: number;
    results: ScanResultCard[];
    totalCount?: number;
    selectedWorkerId: number | null;
    onSelectWorker: (worker: ScanResultCard | null) => void;
    initialViewport?: SavedScanMapViewport | null;
    onViewportChange?: (viewport: SavedScanMapViewport) => void;
}

let cachedLeaflet: typeof Leaflet | null = null;

interface WorkerLayerEntry {
    marker: Leaflet.Marker;
    result: ScanResultCard;
    rankIndex: number;
}

const MIN_WORKER_SPACING_PX = 54;
const DEFAULT_MIN_NEIGHBORHOOD_ZOOM = 14;
const DEFAULT_MAX_FIT_ZOOM = 15;
const FIT_PADDING_TOP_LEFT: [number, number] = [52, 68];
const FIT_PADDING_BOTTOM_RIGHT: [number, number] = [52, 68];
const FIT_TOTAL_PADDING: [number, number] = [
    FIT_PADDING_TOP_LEFT[0] + FIT_PADDING_BOTTOM_RIGHT[0],
    FIT_PADDING_TOP_LEFT[1] + FIT_PADDING_BOTTOM_RIGHT[1],
];

function escapeHtml(text: string): string {
    return text
        .replaceAll('&', '&amp;')
        .replaceAll('<', '&lt;')
        .replaceAll('>', '&gt;')
        .replaceAll('"', '&quot;')
        .replaceAll("'", '&#39;');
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

function buildWorkerMarkerHtml(result: ScanResultCard, isSelected: boolean): string {
    const ariaLabel = escapeHtml(`${result.display_name}, ${result.distance_label}`);
    const mediaHtml = result.cover_photo_url
        ? `<img src="${escapeHtml(result.cover_photo_url)}" alt="" aria-hidden="true" />`
        : `<span class="mpoko-worker-marker-initials" aria-hidden="true">${escapeHtml(getInitials(result.display_name))}</span>`;

    return `
        <button
            type="button"
            data-worker-marker="${result.worker_id}"
            aria-label="${ariaLabel}"
            aria-pressed="${isSelected ? 'true' : 'false'}"
            class="mpoko-worker-marker${isSelected ? ' is-selected' : ''}"
        >
            <span class="mpoko-worker-marker-media">${mediaHtml}</span>
            <span class="mpoko-worker-marker-online" aria-hidden="true"></span>
        </button>
    `;
}

function compareWorkerPriority(a: WorkerLayerEntry, b: WorkerLayerEntry, selectedWorkerId: number | null): number {
    if (selectedWorkerId !== null) {
        const aSelected = a.result.worker_id === selectedWorkerId;
        const bSelected = b.result.worker_id === selectedWorkerId;
        if (aSelected !== bSelected) {
            return aSelected ? -1 : 1;
        }
    }

    return a.rankIndex - b.rankIndex;
}

function getMarkerZIndexOffset(rankIndex: number, totalDisplayed: number, isSelected: boolean): number {
    return isSelected ? 1000 : 100 + Math.max(0, totalDisplayed - rankIndex);
}

function syncMarkerSelectionState(entry: WorkerLayerEntry, totalDisplayed: number, isSelected: boolean): void {
    entry.marker.setZIndexOffset(getMarkerZIndexOffset(entry.rankIndex, totalDisplayed, isSelected));
    const markerButton = entry.marker.getElement()?.querySelector<HTMLElement>('[data-worker-marker]');
    if (markerButton) {
        markerButton.classList.toggle('is-selected', isSelected);
        markerButton.setAttribute('aria-pressed', isSelected ? 'true' : 'false');
    }
}

function syncVisibleWorkerMarkers(
    map: Leaflet.Map,
    workerGroup: Leaflet.LayerGroup,
    entries: Map<number, WorkerLayerEntry>,
    selectedWorkerId: number | null,
): number {
    const totalDisplayed = entries.size;
    const prioritized = Array.from(entries.values()).sort((a, b) => compareWorkerPriority(a, b, selectedWorkerId));

    const acceptedPoints: Array<{ x: number; y: number }> = [];
    const minDistSq = MIN_WORKER_SPACING_PX * MIN_WORKER_SPACING_PX;
    let visibleCount = 0;

    for (const entry of prioritized) {
        const point = map.latLngToLayerPoint([entry.result.zone_lat, entry.result.zone_lng]);
        const collidesWithHigherPriority = acceptedPoints.some((p) => {
            const dx = p.x - point.x;
            const dy = p.y - point.y;
            return dx * dx + dy * dy < minDistSq;
        });

        if (!collidesWithHigherPriority) {
            acceptedPoints.push({ x: point.x, y: point.y });
            visibleCount += 1;

            if (!workerGroup.hasLayer(entry.marker)) {
                entry.marker.addTo(workerGroup);
            }
            syncMarkerSelectionState(entry, totalDisplayed, selectedWorkerId === entry.result.worker_id);
        } else if (workerGroup.hasLayer(entry.marker)) {
            workerGroup.removeLayer(entry.marker);
        }
    }

    return visibleCount;
}

function fitInitialNeighborhoodView(
    map: Leaflet.Map,
    L: typeof Leaflet,
    centerLat: number,
    centerLng: number,
    results: ScanResultCard[],
): void {
    map.invalidateSize({ animate: false });

    if (results.length === 0) {
        map.setView([centerLat, centerLng], 14, { animate: false });
        return;
    }

    const topRanked = results.slice(0, 3);

    // Always include "You" + the top-ranked Sex Worker so the leading result is visible on load,
    // then extend up to the top 3 ranked Sex Workers while keeping a close neighborhood zoom.
    const bounds = L.latLngBounds([
        [centerLat, centerLng],
        [topRanked[0].zone_lat, topRanked[0].zone_lng],
    ]);
    const totalPadding = L.point(FIT_TOTAL_PADDING[0], FIT_TOTAL_PADDING[1]);

    for (let index = 1; index < topRanked.length; index += 1) {
        const candidateBounds = L.latLngBounds(bounds.getSouthWest(), bounds.getNorthEast()).extend([
            topRanked[index].zone_lat,
            topRanked[index].zone_lng,
        ]);
        if (map.getBoundsZoom(candidateBounds, false, totalPadding) >= DEFAULT_MIN_NEIGHBORHOOD_ZOOM) {
            bounds.extend([topRanked[index].zone_lat, topRanked[index].zone_lng]);
        } else {
            break;
        }
    }

    map.fitBounds(bounds, {
        paddingTopLeft: FIT_PADDING_TOP_LEFT,
        paddingBottomRight: FIT_PADDING_BOTTOM_RIGHT,
        maxZoom: DEFAULT_MAX_FIT_ZOOM,
        animate: false,
    });
}

export function FuzzyScanMap({
    scanKey,
    centerLat,
    centerLng,
    radiusKm,
    results,
    totalCount,
    selectedWorkerId,
    onSelectWorker,
    initialViewport = null,
    onViewportChange,
}: FuzzyScanMapProps) {
    const containerRef = useRef<HTMLDivElement | null>(null);
    const leafletRef = useRef<typeof Leaflet | null>(null);
    const mapRef = useRef<Leaflet.Map | null>(null);
    const youLayerGroupRef = useRef<Leaflet.LayerGroup | null>(null);
    const workerLayerGroupRef = useRef<Leaflet.LayerGroup | null>(null);
    const workerLayersRef = useRef<Map<number, WorkerLayerEntry>>(new Map());
    const lastFittedSignatureRef = useRef<string | null>(null);
    const restoredViewportKeyRef = useRef<string | null>(null);
    const initialCenterRef = useRef({ lat: centerLat, lng: centerLng });
    const initialViewportRef = useRef<SavedScanMapViewport | null>(initialViewport);
    const scanKeyRef = useRef(scanKey);
    const selectedWorkerIdRef = useRef<number | null>(selectedWorkerId);
    const onSelectWorkerRef = useRef(onSelectWorker);
    const onViewportChangeRef = useRef(onViewportChange);
    const [mapReady, setMapReady] = useState(false);
    const [visibleCount, setVisibleCount] = useState<number>(results.length);

    scanKeyRef.current = scanKey;
    selectedWorkerIdRef.current = selectedWorkerId;
    onSelectWorkerRef.current = onSelectWorker;
    onViewportChangeRef.current = onViewportChange;

    useEffect(() => {
        if (typeof window === 'undefined' || !containerRef.current) {
            return;
        }

        let cancelled = false;
        let resizeObserver: ResizeObserver | null = null;

        function setupMap(L: typeof Leaflet) {
            if (cancelled || !containerRef.current) {
                return;
            }

            leafletRef.current = L;

            const savedViewport = initialViewportRef.current;
            const hasMatchingSavedViewport = savedViewport !== null && savedViewport.scanKey === scanKeyRef.current;
            const startLat = hasMatchingSavedViewport ? savedViewport.centerLat : initialCenterRef.current.lat;
            const startLng = hasMatchingSavedViewport ? savedViewport.centerLng : initialCenterRef.current.lng;
            const startZoom = hasMatchingSavedViewport ? savedViewport.zoom : 14;
            restoredViewportKeyRef.current = hasMatchingSavedViewport ? scanKeyRef.current : null;

            const map = L.map(containerRef.current, {
                zoomControl: true,
                attributionControl: true,
                zoomSnap: 1,
                zoomDelta: 1,
                wheelPxPerZoomLevel: 50,
                wheelDebounceTime: 25,
                zoomAnimationThreshold: 8,
                fadeAnimation: false,
                inertia: true,
                inertiaDeceleration: 3000,
                bounceAtZoomLimits: false,
                preferCanvas: true,
            }).setView([startLat, startLng], startZoom);

            L.tileLayer('https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png', {
                maxZoom: 19,
                keepBuffer: 3,
                updateWhenZooming: true,
                updateWhenIdle: false,
                attribution: '&copy; OpenStreetMap contributors',
            }).addTo(map);

            const youGroup = L.layerGroup().addTo(map);
            const workerGroup = L.layerGroup().addTo(map);

            const reportViewport = () => {
                const center = map.getCenter();
                onViewportChangeRef.current?.({
                    centerLat: center.lat,
                    centerLng: center.lng,
                    zoom: map.getZoom(),
                    scanKey: scanKeyRef.current,
                });
            };

            map.on('click', () => {
                onSelectWorkerRef.current(null);
            });
            map.on('moveend', reportViewport);
            map.on('zoomend', () => {
                const count = syncVisibleWorkerMarkers(
                    map,
                    workerGroup,
                    workerLayersRef.current,
                    selectedWorkerIdRef.current,
                );
                setVisibleCount(count);
                reportViewport();
            });

            mapRef.current = map;
            youLayerGroupRef.current = youGroup;
            workerLayerGroupRef.current = workerGroup;

            if (typeof ResizeObserver !== 'undefined') {
                resizeObserver = new ResizeObserver(() => {
                    mapRef.current?.invalidateSize({ animate: false });
                });
                resizeObserver.observe(containerRef.current);
            }

            map.invalidateSize({ animate: false });
            setMapReady(true);
        }

        if (cachedLeaflet !== null) {
            setupMap(cachedLeaflet);
        } else {
            void import('leaflet').then((L) => {
                cachedLeaflet = L;
                setupMap(L);
            });
        }

        return () => {
            cancelled = true;
            resizeObserver?.disconnect();
            workerLayersRef.current.clear();
            lastFittedSignatureRef.current = null;
            restoredViewportKeyRef.current = null;
            mapRef.current?.remove();
            mapRef.current = null;
            youLayerGroupRef.current = null;
            workerLayerGroupRef.current = null;
            leafletRef.current = null;
            setMapReady(false);
        };
    }, []);

    // Render prominent "You" origin marker at the Sex Enjoyer's current Scan center.
    useEffect(() => {
        const L = leafletRef.current;
        const youGroup = youLayerGroupRef.current;
        if (!mapReady || !L || !youGroup) {
            return;
        }

        youGroup.clearLayers();

        const youIcon = L.divIcon({
            className: 'mpoko-leaflet-div-icon',
            html: '<div class="mpoko-you-marker" role="img" aria-label="Your location"><span class="mpoko-you-dot-wrap" aria-hidden="true"><span class="mpoko-you-pulse"></span><span class="mpoko-you-dot"></span></span><span class="mpoko-you-label">You</span></div>',
            iconSize: [44, 46],
            iconAnchor: [22, 14],
        });

        L.marker([centerLat, centerLng], {
            icon: youIcon,
            zIndexOffset: 900,
            interactive: false,
            keyboard: false,
        }).addTo(youGroup);
    }, [mapReady, centerLat, centerLng]);

    // Build fixed-coordinate worker markers from server-quantized + jittered zones only (ADR-0003).
    useEffect(() => {
        const L = leafletRef.current;
        const map = mapRef.current;
        const workerGroup = workerLayerGroupRef.current;
        if (!mapReady || !L || !map || !workerGroup) {
            return;
        }

        workerGroup.clearLayers();
        workerLayersRef.current.clear();

        results.forEach((result, rankIndex) => {
            const isSelected = selectedWorkerIdRef.current === result.worker_id;

            const markerIcon = L.divIcon({
                className: 'mpoko-leaflet-div-icon',
                html: buildWorkerMarkerHtml(result, isSelected),
                iconSize: [46, 46],
                iconAnchor: [23, 23],
            });
            const marker = L.marker([result.zone_lat, result.zone_lng], {
                icon: markerIcon,
                zIndexOffset: getMarkerZIndexOffset(rankIndex, results.length, isSelected),
                keyboard: false,
            });
            marker.on('click', (event) => {
                L.DomEvent.stopPropagation(event);
                onSelectWorkerRef.current(result);
            });

            workerLayersRef.current.set(result.worker_id, { marker, result, rankIndex });
        });

        const scanSignature = `${centerLat}:${centerLng}:${radiusKm}:${results
            .map((r) => `${r.worker_id}:${r.zone_lat}:${r.zone_lng}`)
            .join('|')}`;

        if (restoredViewportKeyRef.current === scanKey) {
            lastFittedSignatureRef.current = scanSignature;
            restoredViewportKeyRef.current = null;
        } else if (lastFittedSignatureRef.current !== scanSignature) {
            lastFittedSignatureRef.current = scanSignature;
            fitInitialNeighborhoodView(map, L, centerLat, centerLng, results);
            const fittedCenter = map.getCenter();
            onViewportChangeRef.current?.({
                centerLat: fittedCenter.lat,
                centerLng: fittedCenter.lng,
                zoom: map.getZoom(),
                scanKey,
            });
        }

        const count = syncVisibleWorkerMarkers(map, workerGroup, workerLayersRef.current, selectedWorkerIdRef.current);
        setVisibleCount(count);
    }, [mapReady, scanKey, centerLat, centerLng, radiusKm, results]);

    useEffect(() => {
        const map = mapRef.current;
        const workerGroup = workerLayerGroupRef.current;
        if (!mapReady || !map || !workerGroup) {
            return;
        }

        const count = syncVisibleWorkerMarkers(map, workerGroup, workerLayersRef.current, selectedWorkerId);
        setVisibleCount(count);

        if (selectedWorkerId === null) {
            return;
        }

        const selectedEntry = workerLayersRef.current.get(selectedWorkerId);
        if (!selectedEntry) {
            return;
        }

        const size = map.getSize();
        if (size.x <= 0 || size.y <= 0) {
            return;
        }

        const point = map.latLngToContainerPoint(selectedEntry.marker.getLatLng());
        const bottomReserve = Math.min(230, Math.round(size.y * 0.46));
        const topMargin = 68;
        const sideMargin = 48;
        const maxVisibleY = Math.max(topMargin + 40, size.y - bottomReserve);

        let dx = 0;
        let dy = 0;

        if (point.x < sideMargin) {
            dx = point.x - sideMargin;
        } else if (point.x > size.x - sideMargin) {
            dx = point.x - (size.x - sideMargin);
        }

        if (point.y < topMargin) {
            dy = point.y - topMargin;
        } else if (point.y > maxVisibleY) {
            dy = point.y - maxVisibleY;
        }

        if (dx !== 0 || dy !== 0) {
            map.panBy([dx, dy], { animate: true, duration: 0.35 });
        }
    }, [mapReady, selectedWorkerId]);

    const handleCenterOnYou = useCallback(() => {
        const map = mapRef.current;
        if (!map) {
            return;
        }

        const prefersReducedMotion =
            typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
        const targetZoom = Math.max(map.getZoom(), 14);

        if (prefersReducedMotion) {
            map.setView([centerLat, centerLng], targetZoom, { animate: false });
        } else {
            map.flyTo([centerLat, centerLng], targetZoom, { animate: true, duration: 0.35 });
        }
    }, [centerLat, centerLng]);

    const effectiveTotal = Math.max(totalCount ?? results.length, results.length);
    const isPruned = visibleCount < results.length;
    const isServerCapped = effectiveTotal > results.length;
    const statusPillText = isPruned
        ? `Approximate locations · Top ${visibleCount} of ${effectiveTotal} · Zoom in`
        : isServerCapped
          ? `Approximate locations · Top ${results.length} of ${effectiveTotal}`
          : 'Approximate locations';

    return (
        <div className="mpoko-scan-map relative flex h-full w-full flex-1 flex-col">
            <div
                ref={containerRef}
                aria-label="Fuzzy Scan overview map"
                className="relative z-0 h-full w-full flex-1 bg-zinc-950"
            />

            <div className="pointer-events-none absolute top-2.5 right-2.5 z-10 max-w-[calc(100%-3.75rem)]">
                <span className="inline-flex items-center gap-1.5 rounded-full border border-zinc-700/80 bg-zinc-950/90 px-2.5 py-1 text-[11px] font-medium text-zinc-200 shadow-lg shadow-black/40 backdrop-blur">
                    <span aria-hidden="true" className="h-1.5 w-1.5 shrink-0 rounded-full bg-rose-400" />
                    <span className="truncate">{statusPillText}</span>
                </span>
            </div>

            <button
                type="button"
                aria-label="Center map on your location"
                title="Center on You"
                onClick={handleCenterOnYou}
                className="absolute top-12 right-2.5 z-10 inline-flex h-10 min-h-[40px] w-10 min-w-[40px] cursor-pointer items-center justify-center rounded-xl border border-zinc-700/90 bg-zinc-950/92 text-blue-400 shadow-lg shadow-black/50 backdrop-blur transition hover:border-zinc-600 hover:bg-zinc-900 hover:text-blue-300 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-blue-400"
            >
                <svg
                    viewBox="0 0 24 24"
                    fill="none"
                    aria-hidden="true"
                    className="h-5 w-5"
                    stroke="currentColor"
                    strokeWidth={2}
                >
                    <circle cx="12" cy="12" r="4" />
                    <path strokeLinecap="round" d="M12 2v3M12 19v3M2 12h3M19 12h3" />
                </svg>
            </button>
        </div>
    );
}
