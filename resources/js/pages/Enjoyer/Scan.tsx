import { AppShell } from '@/layouts/AppShell';

export default function Scan() {
    return (
        <AppShell title="Scan">
            <section className="rounded-2xl border border-zinc-800/80 bg-zinc-900/60 p-5">
                <p className="text-xs font-medium tracking-widest text-rose-400 uppercase">Nearby Discovery</p>
                <h1 className="mt-1 text-xl font-semibold tracking-tight text-white">Scan Nearby Sex Workers</h1>
                <p className="mt-2 text-sm leading-6 text-zinc-400">
                    Run a Scan to discover verified Online Sex Workers sorted by approximate distance, filterable by
                    Service and maximum Rate.
                </p>

                <div className="mt-5 rounded-xl border border-dashed border-zinc-700 bg-zinc-950/60 p-4 text-center">
                    <p className="text-sm font-medium text-zinc-200">Scan Controls Coming Next</p>
                    <p className="mt-1 text-xs leading-5 text-zinc-400">
                        Your Sex Enjoyer account is ready. Proximity Scan, Service filters, and Pokes will unlock here.
                    </p>
                </div>
            </section>
        </AppShell>
    );
}
