import { Link, usePage } from '@inertiajs/react';

import type { SharedProps } from '@/types/mpoko';

interface Props {
    laravelVersion: string;
}

export default function Welcome({ laravelVersion }: Props) {
    const { auth } = usePage<SharedProps>().props;
    const user = auth.user;
    const homeHref = user?.role === 'sex_worker' ? '/worker' : '/scan';

    return (
        <div className="min-h-screen bg-zinc-950 text-zinc-100">
            <div className="mx-auto flex min-h-screen max-w-md flex-col justify-between border-x border-zinc-900 px-6 py-8">
                <header className="flex items-center justify-between">
                    <div className="inline-flex items-center gap-2 text-lg font-semibold tracking-tight text-white">
                        <span className="h-2.5 w-2.5 rounded-full bg-rose-500" />
                        <span>Mpoko</span>
                    </div>
                    <span className="rounded-full border border-zinc-800 bg-zinc-900 px-2.5 py-1 text-[11px] font-medium text-zinc-300">
                        18+ Adults Only
                    </span>
                </header>

                <main className="my-auto space-y-6 py-10">
                    <div className="space-y-3">
                        <p className="text-xs font-medium tracking-widest text-rose-400 uppercase">
                            Discreet Proximity Discovery
                        </p>
                        <h1 className="text-3xl font-semibold tracking-tight text-white">
                            Connect nearby for mutually confirmed Link-Ups.
                        </h1>
                        <p className="text-sm leading-6 text-zinc-400">
                            Mpoko connects verified Sex Workers and adult Sex Enjoyers through proximity Scans,
                            time-limited Pokes, private Conversations, and outcall Link-Ups.
                        </p>
                    </div>

                    <div className="grid gap-3">
                        <div className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                            <h2 className="text-sm font-medium text-white">Privacy by design</h2>
                            <p className="mt-1 text-xs leading-5 text-zinc-400">
                                Choose a public Display Name. Real legal names, email addresses, and exact coordinates
                                are never shown to other users.
                            </p>
                        </div>
                        <div className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-4">
                            <h2 className="text-sm font-medium text-white">Single-role accounts</h2>
                            <p className="mt-1 text-xs leading-5 text-zinc-400">
                                Register once as a Sex Worker or a Sex Enjoyer with dedicated tools and Verification
                                safeguards.
                            </p>
                        </div>
                    </div>

                    <div className="flex flex-col gap-3 pt-2">
                        {user ? (
                            <Link
                                href={homeHref}
                                className="inline-flex w-full items-center justify-center rounded-xl bg-rose-500 px-4 py-3 text-sm font-semibold text-white transition hover:bg-rose-400"
                            >
                                Continue as {user.display_name}
                            </Link>
                        ) : (
                            <>
                                <Link
                                    href="/register"
                                    className="inline-flex w-full items-center justify-center rounded-xl bg-rose-500 px-4 py-3 text-sm font-semibold text-white transition hover:bg-rose-400"
                                >
                                    Create Account
                                </Link>
                                <Link
                                    href="/login"
                                    className="inline-flex w-full items-center justify-center rounded-xl border border-zinc-800 bg-zinc-900 px-4 py-3 text-sm font-semibold text-zinc-100 transition hover:border-zinc-700 hover:bg-zinc-800"
                                >
                                    Sign In
                                </Link>
                            </>
                        )}
                    </div>
                </main>

                <footer className="flex items-center justify-between border-t border-zinc-900 pt-4 text-xs text-zinc-500">
                    <span>Mpoko</span>
                    <span className="sr-only">Laravel Go v{laravelVersion}</span>
                    <span>Adults 18+ only</span>
                </footer>
            </div>
        </div>
    );
}
