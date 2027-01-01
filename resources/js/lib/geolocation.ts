export interface GeolocationErrorInfo {
    denied: boolean;
    message: string;
}

export type GeolocationContext = 'worker_online' | 'scan' | 'link_up';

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
