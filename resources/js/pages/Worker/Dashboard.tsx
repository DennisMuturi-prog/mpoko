import { Form, Link } from '@inertiajs/react';

import { AppShell } from '@/layouts/AppShell';
import type { SexWorkerProfile, VerificationStatus, WorkerAvailability, WorkerDashboardChecklist } from '@/types/mpoko';

interface Props {
    profile: SexWorkerProfile;
    checklist: WorkerDashboardChecklist;
    fakeVerificationUrl?: string | null;
}

const verificationBadge: Record<VerificationStatus, { label: string; className: string }> = {
    unverified: {
        label: 'Unverified',
        className: 'border-amber-500/30 bg-amber-500/10 text-amber-200',
    },
    pending: {
        label: 'Pending',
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

function formatVerifiedDate(isoDate: string | null): string | null {
    if (!isoDate) {
        return null;
    }

    const parsed = new Date(isoDate);
    if (Number.isNaN(parsed.getTime())) {
        return null;
    }

    return parsed.toLocaleDateString('en-KE', {
        year: 'numeric',
        month: 'short',
        day: 'numeric',
        timeZone: 'UTC',
    });
}

export default function Dashboard({ profile, checklist, fakeVerificationUrl }: Props) {
    const isUnderageLocked = profile.verification_locked_underage;
    const verification = isUnderageLocked
        ? {
              label: 'Locked (Under 18)',
              className: 'border-rose-500/40 bg-rose-500/15 text-rose-200',
          }
        : verificationBadge[profile.verification_status];
    const availability = availabilityBadge[profile.availability];
    const isVerified = profile.verification_status === 'verified';
    const verifiedDate = formatVerifiedDate(profile.verified_at);
    const hasServices = checklist.enabled_services_count > 0;
    const hasCoverPhoto = checklist.has_cover_photo;

    return (
        <AppShell title="Sex Worker Dashboard">
            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="text-xs font-medium tracking-wide text-zinc-400 uppercase">Verification</span>
                    <span className={`rounded-full border px-2.5 py-1 text-xs font-medium ${verification.className}`}>
                        {verification.label}
                    </span>
                </div>

                <div className="mt-3 space-y-3 text-xs leading-5 text-zinc-300">
                    {profile.verification_status === 'unverified' && !isUnderageLocked && (
                        <>
                            <p className="text-zinc-400">
                                Complete automated 18+ identity Verification before going Online to appear in nearby
                                Scans. Mpoko never stores your government ID photos or ID number.
                            </p>
                            <Form action="/worker/verification" method="post">
                                {({ processing }) => (
                                    <button
                                        type="submit"
                                        disabled={processing}
                                        className="w-full rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                                    >
                                        {processing ? 'Starting Verification...' : 'Start Verification'}
                                    </button>
                                )}
                            </Form>
                        </>
                    )}

                    {profile.verification_status === 'pending' && !isUnderageLocked && (
                        <div className="space-y-2.5 rounded-xl border border-sky-500/20 bg-sky-500/10 p-3 text-sky-100">
                            <p className="font-medium">Verification in progress</p>
                            <p className="text-sky-200/80">
                                Your Verification check has started. Once the result is received, your status here will
                                update automatically.
                            </p>
                            {fakeVerificationUrl && (
                                <Link
                                    href={fakeVerificationUrl}
                                    className="inline-flex w-full items-center justify-center rounded-lg bg-sky-500 px-3 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-sky-400"
                                >
                                    Continue Local Verification
                                </Link>
                            )}
                        </div>
                    )}

                    {profile.verification_status === 'needs_review' && !isUnderageLocked && (
                        <div className="space-y-1 rounded-xl border border-orange-500/20 bg-orange-500/10 p-3 text-orange-100">
                            <p className="font-medium">Under manual review</p>
                            <p className="text-orange-200/80">
                                Your Verification result could not be decided automatically and is currently under
                                manual review. Check back shortly.
                            </p>
                        </div>
                    )}

                    {profile.verification_status === 'rejected' && !isUnderageLocked && (
                        <div className="space-y-3 rounded-xl border border-rose-500/20 bg-rose-500/10 p-3 text-rose-100">
                            <div className="space-y-1">
                                <p className="font-medium">Verification was not completed</p>
                                <p className="text-rose-200/80">
                                    Your previous attempt could not be confirmed (for example, due to a blurry ID photo
                                    or low lighting). You can start a new Verification check.
                                </p>
                            </div>
                            <Form action="/worker/verification" method="post">
                                {({ processing }) => (
                                    <button
                                        type="submit"
                                        disabled={processing}
                                        className="w-full rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                                    >
                                        {processing ? 'Starting Verification...' : 'Retry Verification'}
                                    </button>
                                )}
                            </Form>
                        </div>
                    )}

                    {isUnderageLocked && (
                        <div className="space-y-1 rounded-xl border border-rose-500/30 bg-rose-500/15 p-3 text-rose-100">
                            <p className="font-medium">Verification permanently locked</p>
                            <p className="text-rose-200/85">
                                Verification could not confirm that you meet Mpoko&apos;s strict 18+ age requirement.
                                This Sex Worker account is permanently locked from Verification and cannot go Online.
                            </p>
                        </div>
                    )}

                    {isVerified && (
                        <div className="flex items-center justify-between gap-2 rounded-xl border border-emerald-500/20 bg-emerald-500/10 px-3 py-2.5 text-emerald-100">
                            <span className="font-medium">Identity and 18+ Verification passed</span>
                            {verifiedDate && <span className="text-[11px] text-emerald-200/80">{verifiedDate}</span>}
                        </div>
                    )}
                </div>

                <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-zinc-800 pt-3">
                    <span className="text-xs font-medium tracking-wide text-zinc-400 uppercase">
                        Worker Availability
                    </span>
                    <span className={`rounded-full border px-2.5 py-1 text-xs font-medium ${availability.className}`}>
                        {availability.label}
                    </span>
                </div>
            </section>

            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="flex items-center justify-between gap-3">
                    <div>
                        <h1 className="text-sm font-semibold text-white">Getting Started Checklist</h1>
                        <p className="mt-1 text-xs text-zinc-400">
                            Finish each step to start receiving Pokes and confirming Link-Ups.
                        </p>
                    </div>
                    <Link
                        href="/worker/profile"
                        className="shrink-0 rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-xs font-medium text-zinc-100 transition hover:border-rose-500/60 hover:text-rose-200"
                    >
                        Edit Profile
                    </Link>
                </div>

                <ol className="mt-4 space-y-3 text-xs">
                    <li className="flex items-start gap-3">
                        <span
                            className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold ${
                                checklist.has_display_name
                                    ? 'bg-emerald-500/20 text-emerald-300'
                                    : 'bg-amber-500/20 text-amber-200'
                            }`}
                        >
                            1
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Display Name &amp; Bio</p>
                            <p className="text-zinc-400">
                                {checklist.has_display_name
                                    ? 'Your public Display Name is set.'
                                    : 'Choose a public Display Name in your profile.'}
                            </p>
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
                        <span
                            className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold ${
                                hasCoverPhoto ? 'bg-emerald-500/20 text-emerald-300' : 'bg-amber-500/20 text-amber-200'
                            }`}
                        >
                            3
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Scan Cover Photo &amp; Gallery</p>
                            <p className="text-zinc-400">
                                {hasCoverPhoto
                                    ? `Scan cover photo selected (${checklist.gallery_photos_count} / 10 Gallery photos).`
                                    : 'Upload at least one photo to your private Gallery to set a Scan cover.'}
                            </p>
                        </div>
                    </li>

                    <li className="flex items-start gap-3">
                        <span
                            className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full text-[11px] font-semibold ${
                                hasServices ? 'bg-emerald-500/20 text-emerald-300' : 'bg-amber-500/20 text-amber-200'
                            }`}
                        >
                            4
                        </span>
                        <div>
                            <p className="font-medium text-zinc-100">Services &amp; KES Rates</p>
                            <p className="text-zinc-400">
                                {hasServices
                                    ? `${checklist.enabled_services_count} standardized ${checklist.enabled_services_count === 1 ? 'Service' : 'Services'} enabled with KES Rates.`
                                    : 'Enable at least one standardized Service with a listed KES Rate.'}
                            </p>
                        </div>
                    </li>
                </ol>

                <div className="mt-4 border-t border-zinc-800 pt-3">
                    <Link
                        href="/worker/profile"
                        className="inline-flex w-full items-center justify-center rounded-xl bg-zinc-800 px-4 py-2.5 text-xs font-semibold text-white transition hover:bg-zinc-700"
                    >
                        Manage Profile, Services &amp; Gallery
                    </Link>
                </div>
            </section>
        </AppShell>
    );
}
