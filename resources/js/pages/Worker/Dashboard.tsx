import { AppShell } from '@/layouts/AppShell';
import type { SexWorkerProfile, VerificationStatus, WorkerAvailability } from '@/types/mpoko';

interface Props {
    profile: SexWorkerProfile;
}

const verificationBadge: Record<VerificationStatus, { label: string; className: string }> = {
    unverified: {
        label: 'Unverified',
        className: 'border-amber-500/30 bg-amber-500/10 text-amber-200',
    },
    pending: {
        label: 'Verification Pending',
        className: 'border-sky-500/30 bg-sky-500/10 text-sky-200',
    },
    verified: {
        label: 'Verified',
        className: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200',
    },
    needs_review: {
        label: 'Needs Review',
        className: 'border-orange-500/30 bg-orange-500/10 text-orange-200',
    },
    rejected: {
        label: 'Rejected',
        className: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
    },
};

const availabilityBadge: Record<WorkerAvailability, { label: string; className: string }> = {
    offline: {
        label: 'Offline',
        className: 'border-zinc-700 bg-zinc-800/80 text-zinc-300',
    },
    online: {
        label: 'Online',
        className: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200',
    },
    busy: {
        label: 'Busy',
        className: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
    },
};

export default function Dashboard({ profile }: Props) {
    const verification = verificationBadge[profile.verification_status];
    const availability = availabilityBadge[profile.availability];
    const isVerified = profile.verification_status === 'verified';

    return (
        <AppShell title="Sex Worker Dashboard">
            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="text-xs font-medium tracking-wide text-zinc-400 uppercase">Verification</span>
                    <span className={`rounded-full border px-2.5 py-1 text-xs font-medium ${verification.className}`}>
                        {verification.label}
                    </span>
                </div>

                <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-zinc-800 pt-3">
                    <span className="text-xs font-medium tracking-wide text-zinc-400 uppercase">
                        Worker Availability
                    </span>
                    <span className={`rounded-full border px-2.5 py-1 text-xs font-medium ${availability.className}`}>
                        {availability.label}
                    </span>
                </div>

                {!isVerified && (
                    <p className="mt-3 text-xs leading-5 text-zinc-400">
                        Complete identity Verification before going Online to appear in nearby Scans.
                    </p>
                )}
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <h1 className="text-sm font-semibold text-white">Getting Started Checklist</h1>
                <p className="mt-1 text-xs text-zinc-400">
                    Finish each step to start receiving Pokes and confirming Link-Ups.
                </p>

                <ol className="mt-4 space-y-3 text-xs">
                    <li className="flex items-start gap-3">
                        <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-emerald-500/20 text-[11px] font-semibold text-emerald-300">
                            1
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Account &amp; 18+ age check completed</p>
                            <p className="text-zinc-400">Your Sex Worker account and Display Name are set.</p>
                        </div>
                    </li>

                    <li className="flex items-start gap-3">
                        <span
                            className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold ${
                                isVerified ? 'bg-emerald-500/20 text-emerald-300' : 'bg-amber-500/20 text-amber-200'
                            }`}
                        >
                            2
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Pass Verification</p>
                            <p className="text-zinc-400">
                                {isVerified
                                    ? 'Identity and 18+ Verification passed.'
                                    : 'Required before you can go Online in nearby Scans.'}
                            </p>
                        </div>
                    </li>

                    <li className="flex items-start gap-3">
                        <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-zinc-800 text-[11px] font-semibold text-zinc-400">
                            3
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Set up Services, Rates &amp; Gallery</p>
                            <p className="text-zinc-400">
                                Add your bio, Scan cover photo, Gallery photos, Services, and KES Rates.
                            </p>
                        </div>
                    </li>

                    <li className="flex items-start gap-3">
                        <span className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-zinc-800 text-[11px] font-semibold text-zinc-400">
                            4
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Go Online for Scans</p>
                            <p className="text-zinc-400">
                                Toggle Worker Availability to Online when you are ready for incoming Pokes.
                            </p>
                        </div>
                    </li>
                </ol>
            </section>
        </AppShell>
    );
}
