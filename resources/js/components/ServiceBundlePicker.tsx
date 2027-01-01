import { formatKes } from '@/lib/format';

export interface ServiceBundlePickerOption {
    id: number;
    name: string;
    rateKes: number;
    note?: string;
}

export interface ServiceBundlePickerProps {
    options: ServiceBundlePickerOption[];
    selectedIds: number[];
    onToggle: (serviceId: number) => void;
    ariaLabel?: string;
    compact?: boolean;
    className?: string;
}

export function ServiceBundlePicker({
    options,
    selectedIds,
    onToggle,
    ariaLabel = 'Select Services',
    compact = false,
    className = '',
}: ServiceBundlePickerProps) {
    const spacingClass = compact ? 'space-y-2' : 'space-y-2.5';
    const buttonPaddingClass = compact ? 'px-3 py-2.5' : 'p-3';
    const textSizeClass = compact ? 'text-xs' : 'text-sm';
    const unselectedSurfaceClass = compact
        ? 'border-zinc-800 bg-zinc-900/80 hover:border-zinc-700 hover:bg-zinc-900'
        : 'border-zinc-800 bg-zinc-950/80 hover:border-zinc-700 hover:bg-zinc-950';
    const unselectedCheckClass = compact ? 'border-zinc-700 bg-zinc-950' : 'border-zinc-700 bg-zinc-900';

    return (
        <div role="group" aria-label={ariaLabel} className={`${spacingClass} ${className}`.trim()}>
            {options.map((option) => {
                const isSelected = selectedIds.includes(option.id);
                const note = option.note?.trim() ?? '';

                return (
                    <button
                        key={option.id}
                        type="button"
                        aria-pressed={isSelected}
                        onClick={() => onToggle(option.id)}
                        className={`w-full rounded-xl border ${buttonPaddingClass} text-left transition ${
                            isSelected
                                ? 'border-rose-500/60 bg-rose-500/10 ring-1 ring-rose-500/30'
                                : unselectedSurfaceClass
                        }`}
                    >
                        <div className="flex items-center justify-between gap-3">
                            <div className="flex min-w-0 items-center gap-2.5">
                                <span
                                    aria-hidden="true"
                                    className={`flex h-4 w-4 shrink-0 items-center justify-center rounded border transition ${
                                        isSelected ? 'border-rose-400 bg-rose-500 text-white' : unselectedCheckClass
                                    }`}
                                >
                                    {isSelected && (
                                        <svg
                                            viewBox="0 0 12 12"
                                            fill="none"
                                            className="h-3 w-3"
                                            stroke="currentColor"
                                            strokeWidth={2}
                                        >
                                            <path
                                                strokeLinecap="round"
                                                strokeLinejoin="round"
                                                d="M2.5 6.25L5 8.75L9.5 3.5"
                                            />
                                        </svg>
                                    )}
                                </span>
                                <span className={`truncate ${textSizeClass} font-medium text-white`}>
                                    {option.name}
                                </span>
                            </div>
                            <span className={`shrink-0 ${textSizeClass} font-semibold text-rose-300`}>
                                {formatKes(option.rateKes)}
                            </span>
                        </div>
                        {note !== '' && <p className="mt-1.5 pl-6.5 text-xs leading-5 text-zinc-400">{note}</p>}
                    </button>
                );
            })}
        </div>
    );
}
