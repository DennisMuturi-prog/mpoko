import type * as Leaflet from 'leaflet';
import { useCallback, useEffect, useRef, useState } from 'react';

import {
    buildScanClusters,
    CLUSTER_SPLIT_MAX_ZOOM,
    countGroupedWorkers,
    MIN_WORKER_SPACING_PX,
    type ProjectedScanWorker,
    type ScanMapCluster,
    willClusterSplitAtZoom,
} from '@/lib/scanClusters';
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
    onOpenList?: (scopedWorkers?: ScanResultCard[]) => void;
    initialViewport?: SavedScanMapViewport | null;
    onViewportChange?: (viewport: SavedScanMapViewport) => void;
}

let cachedLeaflet: typeof Leaflet | null = null;

interface RenderedClusterEntry {
    cluster: ScanMapCluster;
    marker: Leaflet.Marker;
    signature: string;
}

const DEFAULT_MIN_NEIGHBORHOOD_ZOOM = 14;
const DEFAULT_MAX_FIT_ZOOM = CLUSTER_SPLIT_MAX_ZOOM;
const FIT_PADDING_TOP_LEFT: [number, number] = [52, 68];
const FIT_PADDING_BOTTOM_RIGHT: [number, number] = [52, 68];
const FIT_TOTAL_PADDING: [number, number] = [
    FIT_PADDING_TOP_LEFT[0] + FIT_PADDING_BOTTOM_RIGHT[0],
    FIT_PADDING_TOP_LEFT[1] + FIT_PADDING_BOTTOM_RIGHT[1],
];

function prefersReducedMotion(): boolean {
    return typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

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

function buildMarkerMediaHtml(result: ScanResultCard): string {
    return result.cover_photo_url
        ? `<img src="${escapeHtml(result.cover_photo_url)}" alt="" aria-hidden="true" />`
        : `<span class="mpoko-worker-marker-initials" aria-hidden="true">${escapeHtml(getInitials(result.display_name))}</span>`;
}

function buildWorkerMarkerHtml(result: ScanResultCard, isSelected: boolean): string {
    const ariaLabel = escapeHtml(`${result.display_name}, ${result.distance_label}`);
    const mediaHtml = buildMarkerMediaHtml(result);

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

function buildClusterMarkerHtml(cluster: ScanMapCluster, containsSelected: boolean, canSplit: boolean): string {
    const leader = cluster.leader;
    const actionHint = canSplit ? 'Zoom in to inspect' : 'View in List';
    const ariaLabel = escapeHtml(
        `${cluster.members.length} Online Sex Workers in this area, including ${leader.display_name}. ${actionHint}`,
    );
    const mediaHtml = buildMarkerMediaHtml(leader);

    return `
        <button
            type="button"
            data-cluster-marker="${leader.worker_id}"
            data-cluster-count="${cluster.members.length}"
            aria-label="${ariaLabel}"
            class="mpoko-worker-marker mpoko-worker-marker-cluster${containsSelected ? ' is-selected' : ''}"
        >
            <span class="mpoko-worker-marker-media">${mediaHtml}</span>
            <span class="mpoko-worker-marker-online" aria-hidden="true"></span>
            <span class="mpoko-worker-marker-badge" aria-hidden="true">+${cluster.hiddenCount}</span>
        </button>
    `;
}

function getMarkerZIndexOffset(
    clusterIndex: number,
    totalClusters: number,
    isSelected: boolean,
    isCluster: boolean,
): number {
    if (isSelected) {
        return 1000;
    }

    const baseOffset = isCluster ? 250 : 100;
    return baseOffset + Math.max(0, totalClusters - clusterIndex);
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
    onOpenList,
    initialViewport = null,
    onViewportChange,
}: FuzzyScanMapProps) {
    const containerRef = useRef<HTMLDivElement | null>(null);
    const leafletRef = useRef<typeof Leaflet | null>(null);
    const mapRef = useRef<Leaflet.Map | null>(null);
    const youLayerGroupRef = useRef<Leaflet.LayerGroup | null>(null);
    const workerLayerGroupRef = useRef<Leaflet.LayerGroup | null>(null);
    const renderedClustersRef = useRef<RenderedClusterEntry[]>([]);
    const lastFittedSignatureRef = useRef<string | null>(null);
    const restoredViewportKeyRef = useRef<string | null>(null);
    const initialCenterRef = useRef({ lat: centerLat, lng: centerLng });
    const initialViewportRef = useRef<SavedScanMapViewport | null>(initialViewport);
    const scanKeyRef = useRef(scanKey);
    const resultsRef = useRef(results);
    const selectedWorkerIdRef = useRef<number | null>(selectedWorkerId);
    const onSelectWorkerRef = useRef(onSelectWorker);
    const onOpenListRef = useRef(onOpenList);
    const onViewportChangeRef = useRef(onViewportChange);
    const [mapReady, setMapReady] = useState(false);
    const [groupedCount, setGroupedCount] = useState<number>(0);

    scanKeyRef.current = scanKey;
    resultsRef.current = results;
    selectedWorkerIdRef.current = selectedWorkerId;
    onSelectWorkerRef.current = onSelectWorker;
    onOpenListRef.current = onOpenList;
    onViewportChangeRef.current = onViewportChange;

    const syncClusterMarkers = useCallback(() => {
        const L = leafletRef.current;
        const map = mapRef.current;
        const workerGroup = workerLayerGroupRef.current;
        if (!L || !map || !workerGroup) {
            return;
        }

        const currentResults = resultsRef.current;
        const currentSelectedWorkerId = selectedWorkerIdRef.current;
        const projected: ProjectedScanWorker[] = currentResults.map((result, rankIndex) => {
            const point = map.latLngToLayerPoint([result.zone_lat, result.zone_lng]);
            return {
                result,
                rankIndex,
                x: point.x,
                y: point.y,
            };
        });

        const clusters = buildScanClusters(projected, currentSelectedWorkerId, MIN_WORKER_SPACING_PX);
        const currentZoom = map.getZoom();
        const totalClusters = clusters.length;
        const projectRounded = (lat: number, lng: number, zoom: number) => map.project([lat, lng], zoom).round();

        const planned = clusters.map((cluster) => {
            const isMultiWorker = cluster.members.length > 1;
            const containsSelected =
                currentSelectedWorkerId !== null &&
                cluster.members.some((member) => member.worker_id === currentSelectedWorkerId);
            const canSplit =
                isMultiWorker &&
                currentZoom < CLUSTER_SPLIT_MAX_ZOOM &&
                willClusterSplitAtZoom(cluster.members, CLUSTER_SPLIT_MAX_ZOOM, projectRounded, MIN_WORKER_SPACING_PX);
            const signature = `${cluster.id}:${cluster.leader.worker_id}:${cluster.lat}:${cluster.lng}:${canSplit ? 1 : 0}`;
            return { cluster, isMultiWorker, containsSelected, canSplit, signature };
        });

        const previous = renderedClustersRef.current;
        const canReuseMarkers =
            planned.length === previous.length &&
            planned.every((item, index) => item.signature === previous[index]?.signature);

        if (canReuseMarkers) {
            planned.forEach((item, clusterIndex) => {
                const entry = previous[clusterIndex];
                entry.cluster = item.cluster;
                entry.marker.setZIndexOffset(
                    getMarkerZIndexOffset(clusterIndex, totalClusters, item.containsSelected, item.isMultiWorker),
                );
                const selector = item.isMultiWorker ? '[data-cluster-marker]' : '[data-worker-marker]';
                const markerButton = entry.marker.getElement()?.querySelector<HTMLElement>(selector);
                if (markerButton) {
                    markerButton.classList.toggle('is-selected', item.containsSelected);
                    if (!item.isMultiWorker) {
                        markerButton.setAttribute('aria-pressed', item.containsSelected ? 'true' : 'false');
                    }
                }
            });
            setGroupedCount(countGroupedWorkers(clusters));
            return;
        }

        const activeEl = typeof document !== 'undefined' ? document.activeElement : null;
        let focusedWorkerId: number | null = null;
        if (activeEl instanceof HTMLElement && containerRef.current?.contains(activeEl)) {
            const rawId = activeEl.dataset.workerMarker ?? activeEl.dataset.clusterMarker ?? null;
            if (rawId !== null) {
                const parsedId = Number(rawId);
                if (Number.isFinite(parsedId)) {
                    focusedWorkerId = parsedId;
                }
            }
        }

        const nextRendered: RenderedClusterEntry[] = [];

        workerGroup.clearLayers();

        planned.forEach(({ cluster, isMultiWorker, containsSelected, canSplit, signature }, clusterIndex) => {
            const leader = cluster.leader;
            const html = isMultiWorker
                ? buildClusterMarkerHtml(cluster, containsSelected, canSplit)
                : buildWorkerMarkerHtml(leader, containsSelected);

            const markerIcon = L.divIcon({
                className: 'mpoko-leaflet-div-icon',
                html,
                iconSize: [46, 46],
                iconAnchor: [23, 23],
            });
            const marker = L.marker([cluster.lat, cluster.lng], {
                icon: markerIcon,
                zIndexOffset: getMarkerZIndexOffset(clusterIndex, totalClusters, containsSelected, isMultiWorker),
                keyboard: false,
            });

            if (isMultiWorker) {
                marker.on('click', (event) => {
                    L.DomEvent.stopPropagation(event);
                    onSelectWorkerRef.current(null);

                    const zoomNow = map.getZoom();
                    const splitAtTarget =
                        zoomNow < CLUSTER_SPLIT_MAX_ZOOM &&
                        willClusterSplitAtZoom(
                            cluster.members,
                            CLUSTER_SPLIT_MAX_ZOOM,
                            (lat, lng, zoom) => map.project([lat, lng], zoom).round(),
                            MIN_WORKER_SPACING_PX,
                        );

                    if (splitAtTarget) {
                        const reducedMotion = prefersReducedMotion();
                        const bounds = L.latLngBounds(
                            cluster.members.map((member) => [member.zone_lat, member.zone_lng] as [number, number]),
                        );
                        const boundsZoom = map.getBoundsZoom(
                            bounds,
                            false,
                            L.point(FIT_TOTAL_PADDING[0], FIT_TOTAL_PADDING[1]),
                        );

                        if (boundsZoom > zoomNow) {
                            map.fitBounds(bounds, {
                                paddingTopLeft: FIT_PADDING_TOP_LEFT,
                                paddingBottomRight: FIT_PADDING_BOTTOM_RIGHT,
                                maxZoom: CLUSTER_SPLIT_MAX_ZOOM,
                                animate: !reducedMotion,
                            });
                        } else {
                            map.setView([cluster.lat, cluster.lng], Math.min(CLUSTER_SPLIT_MAX_ZOOM, zoomNow + 1), {
                                animate: !reducedMotion,
                            });
                        }
                    } else {
                        onOpenListRef.current?.(cluster.members);
                    }
                });
            } else {
                marker.on('click', (event) => {
                    L.DomEvent.stopPropagation(event);
                    onSelectWorkerRef.current(leader);
                });
            }

            marker.addTo(workerGroup);
            nextRendered.push({ cluster, marker, signature });
        });

        renderedClustersRef.current = nextRendered;
        if (focusedWorkerId !== null) {
            const targetEntry = nextRendered.find((entry) =>
                entry.cluster.members.some((member) => member.worker_id === focusedWorkerId),
            );
            const targetBtn = targetEntry?.marker
                .getElement()
                ?.querySelector<HTMLElement>('[data-worker-marker], [data-cluster-marker]');
            targetBtn?.focus({ preventScroll: true });
        }
        setGroupedCount(countGroupedWorkers(clusters));
    }, []);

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
                syncClusterMarkers();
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
            renderedClustersRef.current = [];
            lastFittedSignatureRef.current = null;
            restoredViewportKeyRef.current = null;
            mapRef.current?.remove();
            mapRef.current = null;
            youLayerGroupRef.current = null;
            workerLayerGroupRef.current = null;
            leafletRef.current = null;
            setMapReady(false);
        };
    }, [syncClusterMarkers]);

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

    // Build fixed-coordinate worker cluster markers from server-quantized + jittered zones only (ADR-0003).
    useEffect(() => {
        const L = leafletRef.current;
        const map = mapRef.current;
        const workerGroup = workerLayerGroupRef.current;
        if (!mapReady || !L || !map || !workerGroup) {
            return;
        }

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

        syncClusterMarkers();
    }, [mapReady, scanKey, centerLat, centerLng, radiusKm, results, syncClusterMarkers]);

    useEffect(() => {
        const map = mapRef.current;
        const workerGroup = workerLayerGroupRef.current;
        if (!mapReady || !map || !workerGroup) {
            return;
        }

        syncClusterMarkers();

        if (selectedWorkerId === null) {
            return;
        }

        const selectedEntry = renderedClustersRef.current.find((entry) =>
            entry.cluster.members.some((member) => member.worker_id === selectedWorkerId),
        );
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
            map.panBy([dx, dy], { animate: !prefersReducedMotion(), duration: 0.35 });
        }
    }, [mapReady, selectedWorkerId, syncClusterMarkers]);

    const handleCenterOnYou = useCallback(() => {
        const map = mapRef.current;
        if (!map) {
            return;
        }

        const targetZoom = Math.max(map.getZoom(), 14);

        if (prefersReducedMotion()) {
            map.setView([centerLat, centerLng], targetZoom, { animate: false });
        } else {
            map.flyTo([centerLat, centerLng], targetZoom, { animate: true, duration: 0.35 });
        }
    }, [centerLat, centerLng]);

    const effectiveTotal = Math.max(totalCount ?? results.length, results.length);
    const isServerCapped = effectiveTotal > results.length;
    const statusPillText =
        groupedCount > 0
            ? `Approximate locations · ${groupedCount} in clusters`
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
                {groupedCount > 0 && onOpenList ? (
                    <button
                        type="button"
                        onClick={() => onOpenList()}
                        aria-label={`Approximate locations, ${groupedCount} in clusters. View List`}
                        className="pointer-events-auto inline-flex min-h-[32px] max-w-full cursor-pointer items-center gap-1.5 rounded-full border border-zinc-700/90 bg-zinc-950/92 py-1 pr-1.5 pl-2.5 text-[11px] font-medium whitespace-nowrap text-zinc-200 shadow-lg shadow-black/40 backdrop-blur transition hover:border-rose-500/60 hover:bg-zinc-900 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rose-400"
                    >
                        <span aria-hidden="true" className="h-1.5 w-1.5 shrink-0 rounded-full bg-rose-400" />
                        <span className="min-w-0 truncate">{statusPillText}</span>
                        <span className="shrink-0 rounded-full bg-rose-500/20 px-2 py-0.5 text-[10px] font-semibold text-rose-200 ring-1 ring-rose-400/40">
                            View List
                        </span>
                    </button>
                ) : (
                    <span className="inline-flex max-w-full items-center gap-1.5 rounded-full border border-zinc-700/80 bg-zinc-950/90 px-2.5 py-1 text-[11px] font-medium text-zinc-200 shadow-lg shadow-black/40 backdrop-blur">
                        <span aria-hidden="true" className="h-1.5 w-1.5 shrink-0 rounded-full bg-rose-400" />
                        <span className="truncate">{statusPillText}</span>
                    </span>
                )}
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
