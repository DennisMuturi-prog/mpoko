import type { ScanFilters } from '@/types/mpoko';

const LAST_SCAN_URL_KEY = 'mpoko:last_scan_url';
const LAST_SCAN_USER_KEY = 'mpoko:last_scan_user_id';

export type ScanViewMode = 'map' | 'list';

export interface SavedScanMapViewport {
    centerLat: number;
    centerLng: number;
    zoom: number;
    scanKey: string;
}

export interface SavedScanState {
    userId: number;
    scanKey: string;
    viewMode: ScanViewMode;
    selectedWorkerId: number | null;
    scopedWorkerIds?: number[] | null;
    lastScannedAt: number | null;
    lastScanWasAuto: boolean;
    locationAccuracyM: number | null;
    accuracyNoticeDismissed: boolean;
    viewport: SavedScanMapViewport | null;
}

let savedScanState: SavedScanState | null = null;

export function isActiveScanUrl(url: string): boolean {
    if (!url.startsWith('/scan?')) {
        return false;
    }

    const params = new URLSearchParams(url.slice('/scan?'.length));
    return params.has('lat') && params.has('lng');
}

export function readLastScanUrl(userId: number | null): string | null {
    if (userId === null || typeof window === 'undefined') {
        return null;
    }

    try {
        const storedUserId = window.sessionStorage.getItem(LAST_SCAN_USER_KEY);
        if (storedUserId !== null && Number(storedUserId) !== userId) {
            window.sessionStorage.removeItem(LAST_SCAN_URL_KEY);
            window.sessionStorage.removeItem(LAST_SCAN_USER_KEY);
            return null;
        }

        const stored = window.sessionStorage.getItem(LAST_SCAN_URL_KEY);
        return stored && isActiveScanUrl(stored) ? stored : null;
    } catch {
        return null;
    }
}

export function saveLastScanUrl(userId: number, url: string): void {
    if (typeof window === 'undefined' || !isActiveScanUrl(url)) {
        return;
    }

    try {
        window.sessionStorage.setItem(LAST_SCAN_URL_KEY, url);
        window.sessionStorage.setItem(LAST_SCAN_USER_KEY, String(userId));
    } catch {
        // Ignore storage errors in restricted browsing contexts.
    }
}

export function clearLastScanUrl(): void {
    clearSavedScanState();

    if (typeof window === 'undefined') {
        return;
    }

    try {
        window.sessionStorage.removeItem(LAST_SCAN_URL_KEY);
        window.sessionStorage.removeItem(LAST_SCAN_USER_KEY);
    } catch {
        // Ignore storage errors in restricted browsing contexts.
    }
}

export function buildScanStateKey(filters: ScanFilters): string {
    return [
        filters.lat !== null ? filters.lat.toFixed(6) : '',
        filters.lng !== null ? filters.lng.toFixed(6) : '',
        String(filters.radius_km),
        filters.service_id !== null ? String(filters.service_id) : '',
        filters.max_rate_kes !== null ? String(filters.max_rate_kes) : '',
    ].join('|');
}

export function readSavedScanState(userId: number | null, scanKey: string): SavedScanState | null {
    if (userId === null || savedScanState === null) {
        return null;
    }

    if (savedScanState.userId !== userId || savedScanState.scanKey !== scanKey) {
        return null;
    }

    return savedScanState;
}

export function saveScanState(next: SavedScanState): void {
    savedScanState = {
        ...next,
        scopedWorkerIds: next.scopedWorkerIds ? [...next.scopedWorkerIds] : null,
    };
}

export function clearSavedScanState(): void {
    savedScanState = null;
}

export function reconcileScopedWorkerIds(
    scopedWorkerIds: number[] | null | undefined,
    availableWorkerIds: readonly number[],
): number[] | null {
    if (!scopedWorkerIds || scopedWorkerIds.length === 0) {
        return null;
    }

    const available = new Set(availableWorkerIds);
    const seen = new Set<number>();
    const reconciled: number[] = [];

    for (const id of scopedWorkerIds) {
        if (available.has(id) && !seen.has(id)) {
            seen.add(id);
            reconciled.push(id);
        }
    }

    return reconciled.length > 0 ? reconciled : null;
}
