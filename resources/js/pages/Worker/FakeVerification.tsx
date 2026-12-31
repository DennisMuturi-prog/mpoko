import { Form, Link } from '@inertiajs/react';

import { AppShell } from '@/layouts/AppShell';
import type { SexWorkerProfile } from '@/types/mpoko';

interface Props {
    providerRef: string;
    profile: SexWorkerProfile;
}

const outcomes = [
    {
        decision: 'approve',
        label: 'Approve (18+)',
        description: 'Confirm adult age and mark this Sex Worker profile as Verified.',
        className: 'bg-emerald-500 text-zinc-950 hover:bg-emerald-400',
    },
    {
        decision: 'needs_review',
        label: 'Needs Review',
        description: 'Mark Verification as inconclusive and route to manual admin review.',
        className: 'bg-orange-500 text-zinc-950 hover:bg-orange-400',
    },
    {
        decision: 'reject_retryable',
        label: 'Reject (Blurry ID — Retryable)',
        description: 'Reject this attempt while allowing the Sex Worker to retry Verification.',
        className: 'bg-amber-500 text-zinc-950 hover:bg-amber-400',
    },
    {
        decision: 'reject_underage',
        label: 'Reject (Under 18 — Permanent Lock)',
        description: 'Reject as under 18, permanently lock Verification, and force Offline.',
        className: 'bg-rose-600 text-white hover:bg-rose-500',
    },
] as const;

export default function FakeVerification({ providerRef }: Props) {
    return (
        <AppShell title="Local Verification">
            <section className="space-y-4 rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                <div className="space-y-1">
                    <span className="inline-flex rounded-full border border-sky-500/30 bg-sky-500/10 px-2.5 py-0.5 text-[11px] font-medium text-sky-200">
                        Local Test Flow
                    </span>
                    <h1 className="text-base font-semibold text-white">Complete Local Verification</h1>
                    <p className="text-xs leading-5 text-zinc-400">
                        Choose a simulated Verification outcome below. This local screen replaces the external hosted
                        Verification flow during development and automated testing.
                    </p>
                </div>

                <div className="rounded-xl border border-zinc-800 bg-zinc-950/70 px-3 py-2 text-xs text-zinc-400">
                    Reference: <span className="font-mono text-zinc-200">{providerRef}</span>
                </div>

                <div className="space-y-3">
                    {outcomes.map((outcome) => (
                        <Form
                            key={outcome.decision}
                            action="/worker/verification/fake"
                            method="post"
                            className="space-y-1.5 rounded-xl border border-zinc-800/90 bg-zinc-950/60 p-3"
                        >
                            {({ processing }) => (
                                <>
                                    <input type="hidden" name="provider_ref" value={providerRef} />
                                    <input type="hidden" name="decision" value={outcome.decision} />
                                    <button
                                        type="submit"
                                        disabled={processing}
                                        className={`w-full rounded-lg px-3.5 py-2.5 text-sm font-semibold transition disabled:opacity-60 ${outcome.className}`}
                                    >
                                        {outcome.label}
                                    </button>
                                    <p className="text-xs text-zinc-400">{outcome.description}</p>
                                </>
                            )}
                        </Form>
                    ))}
                </div>

                <div className="border-t border-zinc-800 pt-3 text-center">
                    <Link href="/worker" className="text-xs font-medium text-zinc-400 hover:text-zinc-200">
                        Back to Sex Worker Dashboard
                    </Link>
                </div>
            </section>
        </AppShell>
    );
}
