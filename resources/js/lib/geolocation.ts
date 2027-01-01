import { useCallback, useEffect, useState } from 'react';

export interface GeolocationErrorInfo {
    denied: boolean;
    message: string;
}

export type GeolocationContext = 'worker_online' | 'scan' | 'link_up';

export type LocationPermissionReason = 'scan' | 'worker_online' | 'link_up_live' | 'link_up_pin';

export type LocationPermissionState = 'checking' | 'granted' | 'prompt' | 'denied' | 'unknown';

const SESSION_GRANTED_KEY = 'mpoko:geo_granted';

const geolocationMessages: Record<GeolocationContext, { denied: string; timeout: string; unavailable: string }> = {
    worker_online: {
        denied: 'Location access was denied. Mpoko needs your approximate location while Online so nearby Scans can find you.',
        timeout: 'Location request timed out. Move to an area with better GPS signal and try again.',
        unavailable: 'Could not determine your current location. Check device location services and try again.',
    },
    scan: {
        denied: 'Location access was denied. Enable location permission to run a nearby Scan.',
        timeout: 'Location request timed out. Check your GPS signal and try scanning again.',
        unavailable: 'Could not read your current location. Make sure location services are enabled and try again.',
    },
    link_up: {
        denied: 'Location access was denied by your browser. Enable location permission for Mpoko in your browser settings to stream live GPS, or drop a static meeting-point pin manually below.',
        timeout: 'Location request timed out. Try again or drop a static meeting-point pin instead.',
        unavailable: 'Could not read your device GPS right now. Try again or drop a static meeting-point pin instead.',
    },
};

export interface LocationRationaleCopy {
    badge: string;
    title: string;
    summary: string;
    privacyPoints: string[];
    confirmLabel: string;
}

export const locationRationaleCopy: Record<LocationPermissionReason, LocationRationaleCopy> = {
    scan: {
        badge: 'Location Needed for Scan',
        title: 'Why Mpoko needs your location',
        summary:
            'To scan your local area, Mpoko needs your current location so we can find verified Online Sex Workers within your chosen radius and sort them nearest-first.',
        privacyPoints: [
            'Used only to calculate approximate distances and nearby zones for your Scan.',
            'Your exact GPS coordinates are never shared with other users.',
            'You can revoke location permission anytime in your browser settings.',
        ],
        confirmLabel: 'Continue & Allow Location',
    },
    worker_online: {
        badge: 'Location Needed to Go Online',
        title: 'Why Mpoko needs your location',
        summary:
            'To appear in nearby Scans while Online, Mpoko needs your approximate location so nearby Sex Enjoyers can discover your profile within their search radius.',
        privacyPoints: [
            'Only an approximate zone and rounded distance are shown — never your exact GPS pin.',
            'Location updates run only while you remain Online.',
            'Sharing stops automatically when you switch Offline or enter a Link-Up.',
        ],
        confirmLabel: 'Continue & Go Online',
    },
    link_up_live: {
        badge: 'Location Needed for Live Navigation',
        title: 'Why Mpoko needs your location',
        summary:
            'Mpoko needs your live GPS so your Sex Worker can navigate accurately to your meeting point during this confirmed Link-Up.',
        privacyPoints: [
            'Shared exclusively with this Sex Worker while your Link-Up is active.',
            'You can tap Stop Sharing Location at any moment.',
            'Stops permanently on Arrival, cancellation, or Block.',
        ],
        confirmLabel: 'Continue & Share Live Location',
    },
    link_up_pin: {
        badge: 'Location Needed to Drop Meeting Pin',
        title: 'Why Mpoko needs your location',
        summary:
            'Mpoko will read your GPS once to place a static meeting-point pin for your Sex Worker without continuous live tracking.',
        privacyPoints: [
            'Used only once to place the static pin — does not track your movement.',
            'Shared exclusively inside this active Link-Up.',
            'Cleared permanently once the Link-Up ends, cancels, or is blocked.',
        ],
        confirmLabel: 'Continue & Drop Pin',
    },
};

export function describeGeolocationError(
    err: GeolocationPositionError,
    context: GeolocationContext,
): GeolocationErrorInfo {
    const copy = geolocationMessages[context];

    if (err.code === err.PERMISSION_DENIED) {
        return {
            denied: true,
            message: copy.denied,
        };
    }

    if (err.code === err.TIMEOUT) {
        return {
            denied: false,
            message: copy.timeout,
        };
    }

    return {
        denied: false,
        message: copy.unavailable,
    };
}

function readSessionGranted(): boolean {
    if (typeof window === 'undefined') {
        return false;
    }
    try {
        return window.sessionStorage.getItem(SESSION_GRANTED_KEY) === '1';
    } catch {
        return false;
    }
}

function writeSessionGranted(granted: boolean): void {
    if (typeof window === 'undefined') {
        return;
    }
    try {
        if (granted) {
            window.sessionStorage.setItem(SESSION_GRANTED_KEY, '1');
        } else {
            window.sessionStorage.removeItem(SESSION_GRANTED_KEY);
        }
    } catch {
        // Ignore restricted storage environments.
    }
}

export async function queryLocationPermission(): Promise<LocationPermissionState> {
    if (typeof window === 'undefined') {
        return 'unknown';
    }
    if (!('geolocation' in navigator)) {
        return 'denied';
    }

    if ('permissions' in navigator && typeof navigator.permissions.query === 'function') {
        try {
            const status = await navigator.permissions.query({ name: 'geolocation' as PermissionName });
            if (status.state === 'granted') {
                writeSessionGranted(true);
                return 'granted';
            }
            if (status.state === 'denied') {
                writeSessionGranted(false);
                return 'denied';
            }
            if (status.state === 'prompt') {
                writeSessionGranted(false);
                return 'prompt';
            }
        } catch {
            // Fall through to session fallback when Permissions API is unsupported.
        }
    }

    return readSessionGranted() ? 'granted' : 'unknown';
}

export function useLocationPermission() {
    const [permissionState, setPermissionState] = useState<LocationPermissionState>('checking');

    useEffect(() => {
        if (typeof window === 'undefined') {
            return;
        }
        if (!('geolocation' in navigator)) {
            setPermissionState('denied');
            return;
        }

        let cancelled = false;
        let activeStatus: PermissionStatus | null = null;

        const handleChange = () => {
            if (cancelled || !activeStatus) {
                return;
            }
            const nextState = activeStatus.state;
            if (nextState === 'granted') {
                writeSessionGranted(true);
                setPermissionState('granted');
            } else if (nextState === 'denied') {
                writeSessionGranted(false);
                setPermissionState('denied');
            } else {
                writeSessionGranted(false);
                setPermissionState('prompt');
            }
        };

        void (async () => {
            if ('permissions' in navigator && typeof navigator.permissions.query === 'function') {
                try {
                    const status = await navigator.permissions.query({ name: 'geolocation' as PermissionName });
                    if (cancelled) {
                        return;
                    }
                    activeStatus = status;
                    handleChange();
                    status.addEventListener('change', handleChange);
                    return;
                } catch {
                    // Fall through to session fallback.
                }
            }

            if (!cancelled) {
                setPermissionState(readSessionGranted() ? 'granted' : 'unknown');
            }
        })();

        return () => {
            cancelled = true;
            if (activeStatus) {
                activeStatus.removeEventListener('change', handleChange);
            }
        };
    }, []);

    const markGranted = useCallback(() => {
        writeSessionGranted(true);
        setPermissionState('granted');
    }, []);

    const markDenied = useCallback(() => {
        writeSessionGranted(false);
        setPermissionState('denied');
    }, []);

    const checkPermissionNow = useCallback(async (): Promise<LocationPermissionState> => {
        const next = await queryLocationPermission();
        setPermissionState(next);
        return next;
    }, []);

    return {
        permissionState,
        isGranted: permissionState === 'granted',
        isDenied: permissionState === 'denied',
        markGranted,
        markDenied,
        checkPermissionNow,
    };
}
