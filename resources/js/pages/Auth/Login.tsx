import { Form, Link, usePage } from '@inertiajs/react';

import type { SharedProps } from '@/types/mpoko';

export default function Login() {
    const { flash } = usePage<SharedProps>().props;

    return (
        <div className="min-h-screen bg-zinc-950 text-zinc-100">
            <div className="mx-auto flex min-h-screen max-w-md flex-col justify-between border-x border-zinc-900 px-5 py-7">
                <div>
                    <header className="mb-8 flex items-center justify-between">
                        <Link
                            href="/"
                            className="inline-flex items-center gap-2 text-base font-semibold tracking-tight text-white"
                        >
                            <span className="h-2 w-2 rounded-full bg-rose-500" />
                            <span>Mpoko</span>
                        </Link>
                        <Link href="/register" className="text-xs font-medium text-rose-400 hover:text-rose-300">
                            Create Account
                        </Link>
                    </header>

                    <div className="mb-6 space-y-1">
                        <h1 className="text-2xl font-semibold tracking-tight text-white">Welcome back</h1>
                        <p className="text-sm text-zinc-400">Sign in to your Mpoko account.</p>
                    </div>

                    {flash.status && (
                        <div
                            role="status"
                            className="mb-4 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-4 py-3 text-sm text-emerald-200"
                        >
                            {flash.status}
                        </div>
                    )}

                    {flash.error && (
                        <div
                            role="alert"
                            className="mb-4 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 text-sm text-rose-200"
                        >
                            {flash.error}
                        </div>
                    )}

                    <Form action="/login" method="post" className="space-y-4">
                        {({ errors, processing }) => (
                            <>
                                <div className="space-y-1.5">
                                    <label htmlFor="email" className="block text-xs font-medium text-zinc-300">
                                        Email Address
                                    </label>
                                    <input
                                        id="email"
                                        name="email"
                                        type="email"
                                        required
                                        autoComplete="email"
                                        placeholder="you@example.com"
                                        className="w-full rounded-xl border border-zinc-800 bg-zinc-900 px-3.5 py-2.5 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                    />
                                    {errors.email && <p className="text-xs text-rose-400">{errors.email}</p>}
                                </div>

                                <div className="space-y-1.5">
                                    <label htmlFor="password" className="block text-xs font-medium text-zinc-300">
                                        Password
                                    </label>
                                    <input
                                        id="password"
                                        name="password"
                                        type="password"
                                        required
                                        autoComplete="current-password"
                                        placeholder="Enter your password"
                                        className="w-full rounded-xl border border-zinc-800 bg-zinc-900 px-3.5 py-2.5 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                    />
                                    {errors.password && <p className="text-xs text-rose-400">{errors.password}</p>}
                                </div>

                                <label className="flex items-center gap-2.5 text-xs text-zinc-300">
                                    <input
                                        type="checkbox"
                                        name="remember"
                                        value="1"
                                        className="h-4 w-4 rounded border-zinc-700 bg-zinc-900 accent-rose-500"
                                    />
                                    <span>Keep me signed in on this device</span>
                                </label>

                                <button
                                    type="submit"
                                    disabled={processing}
                                    className="w-full rounded-xl bg-rose-500 px-4 py-3 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                                >
                                    {processing ? 'Signing in...' : 'Sign In'}
                                </button>
                            </>
                        )}
                    </Form>
                </div>

                <p className="mt-6 text-center text-xs text-zinc-400">
                    New to Mpoko?{' '}
                    <Link href="/register" className="font-medium text-rose-400 hover:text-rose-300">
                        Create an account
                    </Link>
                </p>
            </div>
        </div>
    );
}
