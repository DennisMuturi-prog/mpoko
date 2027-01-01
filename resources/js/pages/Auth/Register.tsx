import { Form, Link } from '@inertiajs/react';
import { useState } from 'react';

import { DatePicker, formatDisplayDate, parseIsoDate } from '@/components/DatePicker';
import type { UserRole } from '@/types/mpoko';

const roleOptions: Array<{
    value: UserRole;
    title: string;
    description: string;
}> = [
    {
        value: 'sex_enjoyer',
        title: 'Sex Enjoyer',
        description:
            'Run Scans for nearby Online Sex Workers, send Pokes, negotiate in a Conversation, and confirm Link-Ups.',
    },
    {
        value: 'sex_worker',
        title: 'Sex Worker',
        description:
            'Pass Verification, list your Services and Rates, go Online for Scans, and confirm outcall Link-Ups.',
    },
];

interface RegisterProps {
    today: string;
    max_date_of_birth: string;
}

export default function Register({ today, max_date_of_birth }: RegisterProps) {
    const [selectedRole, setSelectedRole] = useState<UserRole>('sex_enjoyer');
    const maxDobParts = parseIsoDate(max_date_of_birth);
    const maxDobHint = maxDobParts ? `18+ only · on or before ${formatDisplayDate(maxDobParts)}` : '18+ only';

    return (
        <div className="min-h-screen bg-zinc-950 text-zinc-100">
            <div className="mx-auto flex min-h-screen max-w-md flex-col justify-between border-x border-zinc-900 px-5 py-7">
                <div>
                    <header className="mb-6 flex items-center justify-between">
                        <Link
                            href="/"
                            className="inline-flex items-center gap-2 text-base font-semibold tracking-tight text-white"
                        >
                            <span className="h-2 w-2 rounded-full bg-rose-500" />
                            <span>Mpoko</span>
                        </Link>
                        <Link href="/login" className="text-xs font-medium text-rose-400 hover:text-rose-300">
                            Sign In
                        </Link>
                    </header>

                    <div className="mb-6 space-y-1">
                        <h1 className="text-2xl font-semibold tracking-tight text-white">Create your account</h1>
                        <p className="text-sm text-zinc-400">Adults 18+ only. Choose your permanent account role.</p>
                    </div>

                    <Form action="/register" method="post" className="space-y-5">
                        {({ errors, processing }) => (
                            <>
                                <fieldset className="space-y-2.5">
                                    <legend className="text-xs font-medium tracking-wide text-zinc-300 uppercase">
                                        Account Role
                                    </legend>

                                    <div className="grid gap-2.5">
                                        {roleOptions.map((option) => {
                                            const active = selectedRole === option.value;
                                            return (
                                                <label
                                                    key={option.value}
                                                    className={`block cursor-pointer rounded-xl border p-3.5 transition ${
                                                        active
                                                            ? 'border-rose-500 bg-rose-500/10'
                                                            : 'border-zinc-800 bg-zinc-900/60 hover:border-zinc-700'
                                                    }`}
                                                >
                                                    <div className="flex items-start gap-3">
                                                        <input
                                                            type="radio"
                                                            name="role"
                                                            value={option.value}
                                                            checked={active}
                                                            onChange={() => setSelectedRole(option.value)}
                                                            className="mt-1 h-4 w-4 accent-rose-500"
                                                        />
                                                        <div className="space-y-1">
                                                            <p className="text-sm font-semibold text-white">
                                                                {option.title}
                                                            </p>
                                                            <p className="text-xs leading-5 text-zinc-400">
                                                                {option.description}
                                                            </p>
                                                        </div>
                                                    </div>
                                                </label>
                                            );
                                        })}
                                    </div>

                                    <p className="rounded-lg border border-amber-500/25 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
                                        Your role is permanent and cannot be switched later. Register a separate account
                                        if you ever need the other role.
                                    </p>

                                    {errors.role && <p className="text-xs text-rose-400">{errors.role}</p>}
                                </fieldset>

                                <div className="space-y-1.5">
                                    <label htmlFor="display_name" className="block text-xs font-medium text-zinc-300">
                                        Display Name
                                    </label>
                                    <input
                                        id="display_name"
                                        name="display_name"
                                        type="text"
                                        required
                                        minLength={2}
                                        maxLength={60}
                                        autoComplete="nickname"
                                        placeholder="Choose a public pseudonym"
                                        className="w-full rounded-xl border border-zinc-800 bg-zinc-900 px-3.5 py-2.5 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                    />
                                    <p className="text-[11px] text-zinc-500">
                                        Shown to other users. Never use your real legal name.
                                    </p>
                                    {errors.display_name && (
                                        <p className="text-xs text-rose-400">{errors.display_name}</p>
                                    )}
                                </div>

                                <div className="space-y-1.5">
                                    <label htmlFor="date_of_birth" className="block text-xs font-medium text-zinc-300">
                                        Date of Birth (18+ required)
                                    </label>
                                    <DatePicker
                                        id="date_of_birth"
                                        name="date_of_birth"
                                        required
                                        today={today}
                                        max={max_date_of_birth}
                                        autoComplete="bday"
                                        placeholder="Pick your birth date or type YYYY-MM-DD"
                                        maxDateHint={maxDobHint}
                                        maxDateErrorMessage="You must be at least 18 years old to register."
                                        ariaDescribedBy="date_of_birth_help"
                                        hasError={Boolean(errors.date_of_birth)}
                                    />
                                    <p id="date_of_birth_help" className="text-[11px] text-zinc-500">
                                        Used to enforce the 18+ requirement. Your exact date of birth is never shared.
                                    </p>
                                    {errors.date_of_birth && (
                                        <p className="text-xs text-rose-400">{errors.date_of_birth}</p>
                                    )}
                                </div>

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
                                    <p className="text-[11px] text-zinc-500">
                                        Private for sign-in only. Never exposed to other users.
                                    </p>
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
                                        minLength={8}
                                        autoComplete="new-password"
                                        placeholder="At least 8 characters"
                                        className="w-full rounded-xl border border-zinc-800 bg-zinc-900 px-3.5 py-2.5 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                    />
                                    {errors.password && <p className="text-xs text-rose-400">{errors.password}</p>}
                                </div>

                                <div className="space-y-1.5">
                                    <label
                                        htmlFor="password_confirmation"
                                        className="block text-xs font-medium text-zinc-300"
                                    >
                                        Confirm Password
                                    </label>
                                    <input
                                        id="password_confirmation"
                                        name="password_confirmation"
                                        type="password"
                                        required
                                        minLength={8}
                                        autoComplete="new-password"
                                        placeholder="Re-enter your password"
                                        className="w-full rounded-xl border border-zinc-800 bg-zinc-900 px-3.5 py-2.5 text-sm text-white placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                                    />
                                </div>

                                <button
                                    type="submit"
                                    disabled={processing}
                                    className="w-full rounded-xl bg-rose-500 px-4 py-3 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:opacity-60"
                                >
                                    {processing ? 'Creating account...' : 'Create Account'}
                                </button>
                            </>
                        )}
                    </Form>
                </div>

                <p className="mt-6 text-center text-xs text-zinc-400">
                    Already have an account?{' '}
                    <Link href="/login" className="font-medium text-rose-400 hover:text-rose-300">
                        Sign in
                    </Link>
                </p>
            </div>
        </div>
    );
}
