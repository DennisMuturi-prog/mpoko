import { formatKes } from '@/lib/format';
import type { ServiceBundle } from '@/types/mpoko';

export interface ServiceBundleDisplayProps {
    bundle: ServiceBundle;
    variant?: 'compact' | 'detailed';
    label?: string;
    className?: string;
}

export function formatServiceBundleCompact(bundle: ServiceBundle): string {
    const names = bundle.items.map((item) => item.service_name).join(' + ');
    if (names === '') {
        return formatKes(bundle.listed_total_kes);
    }

    return `${names} · ${formatKes(bundle.listed_total_kes)}`;
}

export function ServiceBundleDisplay({
    bundle,
    variant = 'detailed',
    label,
    className = '',
}: ServiceBundleDisplayProps) {
    if (bundle.items.length === 0) {
        return null;
    }

    if (variant === 'compact') {
        return <span className={className}>{formatServiceBundleCompact(bundle)}</span>;
    }

    const heading =
        label ??
        (bundle.items.length === 1 ? 'Service Bundle · 1 Service' : `Service Bundle · ${bundle.items.length} Services`);

    return (
        <div className={`rounded-xl border border-zinc-800/80 bg-zinc-950/70 p-3 ${className}`.trim()}>
            <p className="text-[11px] font-medium tracking-wide text-zinc-400 uppercase">{heading}</p>
            <ul className="mt-2 space-y-1">
                {bundle.items.map((item) => (
                    <li key={item.service_id} className="flex items-center justify-between gap-3 text-xs">
                        <span className="text-zinc-200">{item.service_name}</span>
                        <span className="shrink-0 text-zinc-400">{formatKes(item.listed_rate_kes)}</span>
                    </li>
                ))}
            </ul>
            <div className="mt-2 flex items-center justify-between gap-3 border-t border-zinc-800/80 pt-2 text-xs">
                <span className="font-medium text-zinc-300">Listed total</span>
                <span className="shrink-0 font-semibold text-rose-300">{formatKes(bundle.listed_total_kes)}</span>
            </div>
        </div>
    );
}
