import { router, useForm } from '@inertiajs/react';
import { type FormEvent, useEffect } from 'react';

import { ServiceBundlePicker } from '@/components/ServiceBundlePicker';
import { formatKes } from '@/lib/format';

export interface PokeModalService {
    service_id: number;
    name: string;
    rate_kes: number;
}

interface PokeModalProps {
    open: boolean;
    workerId: number;
    workerDisplayName: string;
    services: PokeModalService[];
    selectedServiceIds: number[];
    onChangeSelectedServiceIds: (ids: number[]) => void;
    onClose: () => void;
}

export function PokeModal({
    open,
    workerId,
    workerDisplayName,
    services,
    selectedServiceIds,
    onChangeSelectedServiceIds,
    onClose,
}: PokeModalProps) {
    const pokeForm = useForm<{ service_ids: number[]; note: string }>({
        service_ids: [],
        note: '',
    });
    const resetPokeForm = pokeForm.reset;
    const clearPokeErrors = pokeForm.clearErrors;

    const pokeErrors = pokeForm.errors as Partial<Record<'service_ids' | 'note' | 'poke', string>>;

    useEffect(() => {
        resetPokeForm();
        clearPokeErrors();
    }, [workerId, resetPokeForm, clearPokeErrors]);

    useEffect(() => {
        if (!open) {
            return;
        }

        const handleKeyDown = (event: KeyboardEvent) => {
            if (event.key === 'Escape' && !pokeForm.processing) {
                onClose();
            }
        };

        window.addEventListener('keydown', handleKeyDown);
        return () => {
            window.removeEventListener('keydown', handleKeyDown);
        };
    }, [open, pokeForm.processing, onClose]);

    if (!open) {
        return null;
    }

    const selectedServices = services.filter((service) => selectedServiceIds.includes(service.service_id));
    const selectedTotalKes = selectedServices.reduce((sum, service) => sum + service.rate_kes, 0);

    const toggleService = (serviceId: number) => {
        onChangeSelectedServiceIds(
            selectedServiceIds.includes(serviceId)
                ? selectedServiceIds.filter((id) => id !== serviceId)
                : [...selectedServiceIds, serviceId],
        );
    };

    const handleSendPoke = (event: FormEvent) => {
        event.preventDefault();
        const orderedServiceIds = selectedServices.map((service) => service.service_id);
        pokeForm.transform((data) => ({
            service_ids: orderedServiceIds,
            note: data.note,
        }));
        pokeForm.post(`/workers/${workerId}/pokes`, {
            preserveScroll: true,
            preserveState: true,
            onSuccess: () => {
                router.flushAll();
            },
        });
    };

    return (
        <div
            role="dialog"
            aria-modal="true"
            aria-labelledby="poke-modal-title"
            onClick={(event) => {
                if (event.target === event.currentTarget && !pokeForm.processing) {
                    onClose();
                }
            }}
            className="fixed inset-0 z-50 flex items-end justify-center bg-zinc-950/80 p-4 backdrop-blur-sm sm:items-center"
        >
            <form
                onSubmit={handleSendPoke}
                className="flex max-h-[90dvh] w-full max-w-md flex-col overflow-hidden rounded-2xl border border-zinc-800 bg-zinc-900 shadow-2xl"
            >
                <div className="flex-1 space-y-4 overflow-y-auto p-5 pb-3">
                    <div className="flex items-start justify-between gap-3">
                        <div className="space-y-1">
                            <h2 id="poke-modal-title" className="text-base font-semibold text-white">
                                Poke {workerDisplayName}
                            </h2>
                            <p className="text-xs leading-5 text-zinc-400">
                                Conversations open only after a Sex Worker accepts your Poke. Pokes expire after 30
                                minutes if unanswered.
                            </p>
                        </div>
                        <button
                            type="button"
                            aria-label="Close Poke dialog"
                            disabled={pokeForm.processing}
                            onClick={onClose}
                            className="inline-flex h-8 w-8 shrink-0 cursor-pointer items-center justify-center rounded-lg border border-zinc-800 bg-zinc-950 text-zinc-400 transition hover:border-zinc-700 hover:text-white disabled:opacity-50"
                        >
                            <svg
                                viewBox="0 0 20 20"
                                fill="none"
                                aria-hidden="true"
                                className="h-4 w-4"
                                stroke="currentColor"
                                strokeWidth={2}
                            >
                                <path strokeLinecap="round" strokeLinejoin="round" d="M5 5l10 10M15 5L5 15" />
                            </svg>
                        </button>
                    </div>

                    {pokeErrors.poke && (
                        <p
                            role="alert"
                            className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-200"
                        >
                            {pokeErrors.poke}
                        </p>
                    )}

                    <div className="space-y-2.5 rounded-xl border border-zinc-800 bg-zinc-950/80 p-3">
                        <div className="flex items-start justify-between gap-2">
                            <div className="min-w-0 space-y-0.5">
                                <span className="block text-[11px] font-medium tracking-wide text-zinc-400 uppercase">
                                    Attached Service Bundle (optional)
                                </span>
                                {selectedServices.length > 0 ? (
                                    <p className="text-xs leading-5 text-zinc-200">
                                        {selectedServices.map((service) => service.name).join(' + ')}
                                    </p>
                                ) : (
                                    <p className="text-xs font-medium text-zinc-200">
                                        General Poke &mdash; no Services selected
                                    </p>
                                )}
                            </div>
                            {selectedServices.length > 0 && (
                                <div className="flex shrink-0 items-center gap-2">
                                    <span className="text-xs font-semibold text-rose-300">
                                        {formatKes(selectedTotalKes)}
                                    </span>
                                    <button
                                        type="button"
                                        onClick={() => onChangeSelectedServiceIds([])}
                                        className="cursor-pointer rounded-md border border-zinc-700 bg-zinc-900 px-2 py-0.5 text-[11px] font-medium text-zinc-300 transition hover:border-zinc-600 hover:text-white"
                                    >
                                        Clear
                                    </button>
                                </div>
                            )}
                        </div>

                        {services.length > 0 && (
                            <div className="max-h-44 overflow-y-auto pr-0.5">
                                <ServiceBundlePicker
                                    options={services.map((service) => ({
                                        id: service.service_id,
                                        name: service.name,
                                        rateKes: service.rate_kes,
                                    }))}
                                    selectedIds={selectedServiceIds}
                                    onToggle={toggleService}
                                    ariaLabel="Select Services for Poke"
                                    compact
                                />
                            </div>
                        )}

                        {pokeErrors.service_ids && (
                            <p role="alert" className="text-xs text-rose-300">
                                {pokeErrors.service_ids}
                            </p>
                        )}
                    </div>

                    <div className="space-y-1.5">
                        <div className="flex items-center justify-between">
                            <label htmlFor="poke-note" className="block text-xs font-medium text-zinc-300">
                                Short note (optional)
                            </label>
                            <span className="text-[11px] text-zinc-500">{pokeForm.data.note.length}/200</span>
                        </div>
                        <textarea
                            id="poke-note"
                            rows={2}
                            maxLength={200}
                            value={pokeForm.data.note}
                            onChange={(e) => pokeForm.setData('note', e.target.value)}
                            placeholder="Introduce yourself briefly or share preferred timing..."
                            className="w-full rounded-xl border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100 placeholder:text-zinc-500 focus:border-rose-500 focus:outline-none"
                        />
                        {pokeErrors.note && <p className="text-xs text-rose-300">{pokeErrors.note}</p>}
                    </div>
                </div>

                <div className="flex items-center gap-2 border-t border-zinc-800/80 bg-zinc-900 px-5 py-3.5">
                    <button
                        type="button"
                        disabled={pokeForm.processing}
                        onClick={onClose}
                        className="min-h-[44px] cursor-pointer rounded-xl border border-zinc-700 bg-zinc-950 px-4 py-2.5 text-xs font-medium text-zinc-200 transition hover:border-zinc-600 hover:text-white disabled:opacity-50"
                    >
                        Cancel
                    </button>
                    <button
                        type="submit"
                        disabled={pokeForm.processing}
                        className="min-h-[44px] flex-1 cursor-pointer rounded-xl bg-rose-500 px-4 py-2.5 text-sm font-semibold text-white transition hover:bg-rose-400 disabled:cursor-not-allowed disabled:opacity-50"
                    >
                        {pokeForm.processing ? 'Sending Poke...' : 'Send a Poke'}
                    </button>
                </div>
            </form>
        </div>
    );
}
