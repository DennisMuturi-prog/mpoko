import { useEffect, useId } from 'react';

import { locationRationaleCopy, type LocationPermissionReason } from '@/lib/geolocation';

export interface LocationPermissionModalProps {
    open: boolean;
    reason: LocationPermissionReason;
    busy?: boolean;
    onConfirm: () => void;
    onCancel: () => void;
}

export function LocationPermissionModal({
    open,
    reason,
    busy = false,
    onConfirm,
    onCancel,
}: LocationPermissionModalProps) {
    const titleId = useId();
    const descriptionId = useId();

    useEffect(() => {
        if (!open) {
            return;
        }

        function handleKeyDown(event: KeyboardEvent) {
            if (event.key === 'Escape' && !busy) {
                onCancel();
            }
        }

        document.addEventListener('keydown', handleKeyDown);
        return () => {
            document.removeEventListener('keydown', handleKeyDown);
        };
    }, [open, busy, onCancel]);

    if (!open) {
        return null;
    }

    const copy = locationRationaleCopy[reason];

    return (
        <div
            className="fixed inset-0 z-50 flex items-end justify-center bg-black/75 p-4 backdrop-blur-xs sm:items-center"
            onClick={() => {
                if (!busy) {
                    onCancel();
                }
            }}
        >
            <div
                role="dialog"
                aria-modal="true"
                aria-labelledby={titleId}
                aria-describedby={descriptionId}
                onClick={(event) => event.stopPropagation()}
                className="w-full max-w-sm rounded-2xl border border-zinc-800 bg-zinc-900 p-5 shadow-2xl shadow-black/80"
            >
                <div className="flex items-start gap-3">
                    <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl border border-rose-500/35 bg-rose-500/15 text-rose-300">
                        <svg
                            viewBox="0 0 24 24"
                            fill="none"
                            aria-hidden="true"
                            className="h-5 w-5"
                            stroke="currentColor"
                            strokeWidth={1.8}
                        >
                            <path
                                strokeLinecap="round"
                                strokeLinejoin="round"
                                d="M12 21s-6.5-5.35-6.5-11a6.5 6.5 0 1113 0c0 5.65-6.5 11-6.5 11z"
                            />
                            <circle cx="12" cy="10" r="2.25" />
                        </svg>
                    </div>
                    <div className="min-w-0">
                        <p className="text-[11px] font-semibold tracking-wider text-rose-400 uppercase">{copy.badge}</p>
                        <h2 id={titleId} className="mt-0.5 text-base font-semibold text-white">
                            {copy.title}
                        </h2>
                    </div>
                </div>

                <p id={descriptionId} className="mt-3 text-xs leading-5 text-zinc-300">
                    {copy.summary}
                </p>

                <ul className="mt-3.5 space-y-2 rounded-xl border border-zinc-800 bg-zinc-950/70 p-3 text-xs leading-5 text-zinc-300">
                    {copy.privacyPoints.map((point) => (
                        <li key={point} className="flex items-start gap-2">
                            <svg
                                viewBox="0 0 16 16"
                                fill="none"
                                aria-hidden="true"
                                className="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-400"
                                stroke="currentColor"
                                strokeWidth={2}
                            >
                                <path strokeLinecap="round" strokeLinejoin="round" d="M3.5 8.5l3 3 6-6.5" />
                            </svg>
                            <span>{point}</span>
                        </li>
                    ))}
                </ul>

                <p className="mt-3 text-[11px] leading-4 text-zinc-400">
                    After tapping continue, your browser will ask you to confirm location access for Mpoko.
                </p>

                <div className="mt-4 flex flex-col gap-2 sm:flex-row-reverse">
                    <button
                        type="button"
                        disabled={busy}
                        onClick={onConfirm}
                        className="w-full rounded-xl bg-rose-500 px-4 py-2.5 text-xs font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60 sm:w-auto sm:flex-1"
                    >
                        {busy ? 'Requesting Location...' : copy.confirmLabel}
                    </button>
                    <button
                        type="button"
                        disabled={busy}
                        onClick={onCancel}
                        className="w-full rounded-xl border border-zinc-700 bg-zinc-950 px-4 py-2.5 text-xs font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white disabled:opacity-60 sm:w-auto"
                    >
                        Not Now
                    </button>
                </div>
            </div>
        </div>
    );
}
