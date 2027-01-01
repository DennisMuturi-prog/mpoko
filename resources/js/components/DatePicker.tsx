import { type KeyboardEvent, useEffect, useId, useMemo, useRef, useState } from 'react';

const MONTH_NAMES = [
    'January',
    'February',
    'March',
    'April',
    'May',
    'June',
    'July',
    'August',
    'September',
    'October',
    'November',
    'December',
] as const;

const SHORT_MONTH_NAMES = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'] as const;

const WEEKDAY_LABELS = ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa'] as const;

const MONTH_NAME_LOOKUP: Record<string, number> = {
    jan: 1,
    january: 1,
    feb: 2,
    february: 2,
    mar: 3,
    march: 3,
    apr: 4,
    april: 4,
    may: 5,
    jun: 6,
    june: 6,
    jul: 7,
    july: 7,
    aug: 8,
    august: 8,
    sep: 9,
    sept: 9,
    september: 9,
    oct: 10,
    october: 10,
    nov: 11,
    november: 11,
    dec: 12,
    december: 12,
};

interface DateParts {
    year: number;
    month: number; // 1..12
    day: number; // 1..31
}

function pad2(n: number): string {
    return String(n).padStart(2, '0');
}

function pad4(n: number): string {
    return String(n).padStart(4, '0');
}

function getDaysInMonth(year: number, month: number): number {
    return new Date(Date.UTC(year, month, 0)).getUTCDate();
}

function getFirstWeekdayOfMonth(year: number, month: number): number {
    return new Date(Date.UTC(year, month - 1, 1)).getUTCDay();
}

function isValidDateParts(year: number, month: number, day: number): boolean {
    if (!Number.isInteger(year) || !Number.isInteger(month) || !Number.isInteger(day)) {
        return false;
    }
    if (year < 1900 || year > 2999 || month < 1 || month > 12 || day < 1) {
        return false;
    }

    return day <= getDaysInMonth(year, month);
}

export function parseIsoDate(value?: string | null): DateParts | null {
    if (!value) {
        return null;
    }

    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value.trim());
    if (!match) {
        return null;
    }

    const year = Number(match[1]);
    const month = Number(match[2]);
    const day = Number(match[3]);
    if (!isValidDateParts(year, month, day)) {
        return null;
    }

    return { year, month, day };
}

export function formatIsoDate(parts: DateParts): string {
    return `${pad4(parts.year)}-${pad2(parts.month)}-${pad2(parts.day)}`;
}

export function formatDisplayDate(parts: DateParts): string {
    return `${parts.day} ${SHORT_MONTH_NAMES[parts.month - 1]} ${parts.year}`;
}

function parseFlexibleDateInput(raw: string): DateParts | null {
    const trimmed = raw.trim();
    if (!trimmed) {
        return null;
    }

    // YYYY-MM-DD or YYYY/MM/DD
    const isoLike = /^(\d{4})[-/](\d{1,2})[-/](\d{1,2})$/.exec(trimmed);
    if (isoLike) {
        const year = Number(isoLike[1]);
        const month = Number(isoLike[2]);
        const day = Number(isoLike[3]);
        return isValidDateParts(year, month, day) ? { year, month, day } : null;
    }

    // DD/MM/YYYY or DD-MM-YYYY or DD.MM.YYYY
    const dmyLike = /^(\d{1,2})[/.-](\d{1,2})[/.-](\d{4})$/.exec(trimmed);
    if (dmyLike) {
        const day = Number(dmyLike[1]);
        const month = Number(dmyLike[2]);
        const year = Number(dmyLike[3]);
        return isValidDateParts(year, month, day) ? { year, month, day } : null;
    }

    // "14 May 1997" or "14 May, 1997"
    const dMonY = /^(\d{1,2})\s+([a-zA-Z]+),?\s+(\d{4})$/.exec(trimmed);
    if (dMonY) {
        const day = Number(dMonY[1]);
        const month = MONTH_NAME_LOOKUP[dMonY[2].toLowerCase()];
        const year = Number(dMonY[3]);
        return month && isValidDateParts(year, month, day) ? { year, month, day } : null;
    }

    // "May 14, 1997" or "May 14 1997"
    const monDY = /^([a-zA-Z]+)\s+(\d{1,2}),?\s+(\d{4})$/.exec(trimmed);
    if (monDY) {
        const month = MONTH_NAME_LOOKUP[monDY[1].toLowerCase()];
        const day = Number(monDY[2]);
        const year = Number(monDY[3]);
        return month && isValidDateParts(year, month, day) ? { year, month, day } : null;
    }

    return null;
}

function getLocalTodayIso(): string {
    const now = new Date();
    return formatIsoDate({
        year: now.getFullYear(),
        month: now.getMonth() + 1,
        day: now.getDate(),
    });
}

function compareYearMonth(aYear: number, aMonth: number, bYear: number, bMonth: number): number {
    if (aYear !== bYear) {
        return aYear - bYear;
    }
    return aMonth - bMonth;
}

function clampViewYearMonth(
    year: number,
    month: number,
    minParts: DateParts,
    maxParts: DateParts | null,
): { year: number; month: number } {
    let nextYear = year;
    let nextMonth = month;

    if (compareYearMonth(nextYear, nextMonth, minParts.year, minParts.month) < 0) {
        nextYear = minParts.year;
        nextMonth = minParts.month;
    }

    if (maxParts && compareYearMonth(nextYear, nextMonth, maxParts.year, maxParts.month) > 0) {
        nextYear = maxParts.year;
        nextMonth = maxParts.month;
    }

    return { year: nextYear, month: nextMonth };
}

export interface DatePickerProps {
    id: string;
    name: string;
    value?: string;
    defaultValue?: string;
    onChange?: (isoDate: string) => void;
    min?: string;
    max?: string;
    today?: string;
    allowFuture?: boolean;
    defaultViewDate?: string;
    placeholder?: string;
    required?: boolean;
    disabled?: boolean;
    autoComplete?: string;
    maxDateHint?: string;
    maxDateErrorMessage?: string;
    ariaDescribedBy?: string;
    hasError?: boolean;
}

export function DatePicker({
    id,
    name,
    value,
    defaultValue = '',
    onChange,
    min = '1900-01-01',
    max,
    today,
    allowFuture = false,
    defaultViewDate,
    placeholder = 'Select date or type YYYY-MM-DD',
    required = false,
    disabled = false,
    autoComplete,
    maxDateHint,
    maxDateErrorMessage,
    ariaDescribedBy,
    hasError = false,
}: DatePickerProps) {
    const popoverId = useId();
    const containerRef = useRef<HTMLDivElement | null>(null);
    const inputRef = useRef<HTMLInputElement | null>(null);
    const activeYearButtonRef = useRef<HTMLButtonElement | null>(null);

    const [clientTodayIso, setClientTodayIso] = useState<string>(() => (parseIsoDate(today) ? today! : ''));

    useEffect(() => {
        if (parseIsoDate(today)) {
            setClientTodayIso(today!);
            return;
        }
        setClientTodayIso(getLocalTodayIso());
    }, [today]);

    const effectiveTodayIso = parseIsoDate(today) ? today! : clientTodayIso;
    const minParts = useMemo(() => parseIsoDate(min) ?? { year: 1900, month: 1, day: 1 }, [min]);
    const minIso = formatIsoDate(minParts);

    const effectiveMaxIso = useMemo(() => {
        const parsedMax = parseIsoDate(max) ? max! : '';
        if (allowFuture) {
            return parsedMax;
        }
        if (parsedMax && effectiveTodayIso) {
            return parsedMax < effectiveTodayIso ? parsedMax : effectiveTodayIso;
        }
        return parsedMax || effectiveTodayIso;
    }, [allowFuture, effectiveTodayIso, max]);

    const maxParts = useMemo(() => parseIsoDate(effectiveMaxIso), [effectiveMaxIso]);

    const isControlled = value !== undefined;
    const [uncontrolledIso, setUncontrolledIso] = useState<string>(() => {
        const initial = parseIsoDate(defaultValue);
        return initial ? formatIsoDate(initial) : '';
    });

    const selectedIso = isControlled ? (parseIsoDate(value) ? value! : '') : uncontrolledIso;
    const selectedParts = useMemo(() => parseIsoDate(selectedIso), [selectedIso]);

    const [inputText, setInputText] = useState<string>(() => (selectedParts ? formatDisplayDate(selectedParts) : ''));
    const [isFocused, setIsFocused] = useState(false);
    const [isOpen, setIsOpen] = useState(false);
    const [panelMode, setPanelMode] = useState<'day' | 'month' | 'year'>('day');
    const [hoveredMonth, setHoveredMonth] = useState<number | null>(null);
    const [hoveredYear, setHoveredYear] = useState<number | null>(null);
    const [inlineError, setInlineError] = useState<string | null>(null);

    useEffect(() => {
        if (!isControlled || isFocused) {
            return;
        }
        setInputText(selectedParts ? formatDisplayDate(selectedParts) : '');
    }, [isControlled, isFocused, selectedParts]);

    const initialView = useMemo(() => {
        const preferred = selectedParts ??
            parseIsoDate(defaultViewDate) ??
            maxParts ??
            parseIsoDate(effectiveTodayIso) ?? { year: 2000, month: 1, day: 1 };

        return clampViewYearMonth(preferred.year, preferred.month, minParts, maxParts);
    }, [defaultViewDate, effectiveTodayIso, maxParts, minParts, selectedParts]);

    const [viewYear, setViewYear] = useState<number>(initialView.year);
    const [viewMonth, setViewMonth] = useState<number>(initialView.month);

    useEffect(() => {
        const clamped = clampViewYearMonth(viewYear, viewMonth, minParts, maxParts);
        if (clamped.year !== viewYear) {
            setViewYear(clamped.year);
        }
        if (clamped.month !== viewMonth) {
            setViewMonth(clamped.month);
        }
    }, [maxParts, minParts, viewMonth, viewYear]);

    useEffect(() => {
        if (!isOpen) {
            return;
        }

        function handlePointerDown(event: PointerEvent) {
            if (containerRef.current && !containerRef.current.contains(event.target as Node)) {
                setIsOpen(false);
                setPanelMode('day');
            }
        }

        function handleKeyDown(event: globalThis.KeyboardEvent) {
            if (event.key === 'Escape') {
                if (panelMode !== 'day') {
                    setPanelMode('day');
                    return;
                }
                setIsOpen(false);
                inputRef.current?.focus();
            }
        }

        document.addEventListener('pointerdown', handlePointerDown);
        document.addEventListener('keydown', handleKeyDown);
        return () => {
            document.removeEventListener('pointerdown', handlePointerDown);
            document.removeEventListener('keydown', handleKeyDown);
        };
    }, [isOpen, panelMode]);

    useEffect(() => {
        if (!isOpen || panelMode !== 'month') {
            setHoveredMonth(null);
        }
        if (!isOpen || panelMode !== 'year') {
            setHoveredYear(null);
        }
        if (isOpen && panelMode === 'year') {
            activeYearButtonRef.current?.scrollIntoView({ block: 'center' });
        }
    }, [isOpen, panelMode]);

    function updateSelectedIso(nextIso: string) {
        if (!isControlled) {
            setUncontrolledIso(nextIso);
        }
        onChange?.(nextIso);
    }

    function setValidationMessage(message: string | null) {
        setInlineError(message);
        inputRef.current?.setCustomValidity(message ?? '');
    }

    function validateDateRange(parts: DateParts): string | null {
        const iso = formatIsoDate(parts);
        if (!allowFuture && effectiveTodayIso && iso > effectiveTodayIso) {
            return 'Future dates are not allowed.';
        }
        if (effectiveMaxIso && iso > effectiveMaxIso) {
            if (maxDateErrorMessage) {
                return maxDateErrorMessage;
            }
            const formattedMax = maxParts ? formatDisplayDate(maxParts) : effectiveMaxIso;
            return `Date must be on or before ${formattedMax}.`;
        }
        if (iso < minIso) {
            return `Date must be on or after ${formatDisplayDate(minParts)}.`;
        }
        return null;
    }

    function openCalendar() {
        if (disabled) {
            return;
        }
        const target = selectedParts ??
            parseIsoDate(defaultViewDate) ??
            maxParts ??
            parseIsoDate(effectiveTodayIso) ?? { year: 2000, month: 1, day: 1 };
        const clamped = clampViewYearMonth(target.year, target.month, minParts, maxParts);
        setViewYear(clamped.year);
        setViewMonth(clamped.month);
        setPanelMode('day');
        setIsOpen(true);
    }

    function closeCalendar() {
        setIsOpen(false);
        setPanelMode('day');
    }

    function handleSelectDay(day: number) {
        const parts: DateParts = { year: viewYear, month: viewMonth, day };
        const rangeError = validateDateRange(parts);
        if (rangeError) {
            setValidationMessage(rangeError);
            return;
        }

        const iso = formatIsoDate(parts);
        updateSelectedIso(iso);
        setInputText(formatDisplayDate(parts));
        setValidationMessage(null);
        closeCalendar();
    }

    function handleClear() {
        updateSelectedIso('');
        setInputText('');
        setValidationMessage(null);
        inputRef.current?.focus();
    }

    function handleInputChange(raw: string) {
        setInputText(raw);

        const trimmed = raw.trim();
        if (!trimmed) {
            updateSelectedIso('');
            setValidationMessage(null);
            return;
        }

        const parsed = parseFlexibleDateInput(trimmed);
        if (!parsed) {
            updateSelectedIso('');
            setInlineError(null);
            inputRef.current?.setCustomValidity('Enter a valid date (e.g. 1997-05-14) or pick one from the calendar.');
            return;
        }

        const rangeError = validateDateRange(parsed);
        if (rangeError) {
            updateSelectedIso('');
            setValidationMessage(rangeError);
            return;
        }

        const iso = formatIsoDate(parsed);
        updateSelectedIso(iso);
        setValidationMessage(null);
        const clamped = clampViewYearMonth(parsed.year, parsed.month, minParts, maxParts);
        setViewYear(clamped.year);
        setViewMonth(clamped.month);
    }

    function handleInputBlur() {
        setIsFocused(false);

        const trimmed = inputText.trim();
        if (!trimmed) {
            updateSelectedIso('');
            setValidationMessage(null);
            return;
        }

        const parsed = parseFlexibleDateInput(trimmed);
        if (!parsed) {
            updateSelectedIso('');
            setValidationMessage('Enter a valid date (e.g. 1997-05-14) or pick one from the calendar.');
            return;
        }

        const rangeError = validateDateRange(parsed);
        if (rangeError) {
            updateSelectedIso('');
            setValidationMessage(rangeError);
            return;
        }

        const iso = formatIsoDate(parsed);
        updateSelectedIso(iso);
        setInputText(formatDisplayDate(parsed));
        setValidationMessage(null);
    }

    function handleInputKeyDown(event: KeyboardEvent<HTMLInputElement>) {
        if (event.key === 'ArrowDown' && !isOpen) {
            event.preventDefault();
            openCalendar();
        } else if (event.key === 'Escape' && isOpen) {
            event.preventDefault();
            closeCalendar();
        }
    }

    function handleContainerBlur(event: React.FocusEvent<HTMLDivElement>) {
        const nextFocused = event.relatedTarget as Node | null;
        if (nextFocused && !containerRef.current?.contains(nextFocused)) {
            closeCalendar();
        }
    }

    const maxYear = maxParts?.year ?? parseIsoDate(effectiveTodayIso)?.year ?? 2026;
    const minYear = minParts.year;

    const yearOptions = useMemo(() => {
        const years: number[] = [];
        for (let y = maxYear; y >= minYear; y -= 1) {
            years.push(y);
        }
        return years;
    }, [maxYear, minYear]);

    const canGoPrevMonth = compareYearMonth(viewYear, viewMonth, minParts.year, minParts.month) > 0;
    const canGoNextMonth = !maxParts || compareYearMonth(viewYear, viewMonth, maxParts.year, maxParts.month) < 0;
    const canGoPrevYear = viewYear > minYear;
    const canGoNextYear = viewYear < maxYear;

    function goPrevMonth() {
        if (!canGoPrevMonth) {
            return;
        }
        if (viewMonth === 1) {
            setViewYear(viewYear - 1);
            setViewMonth(12);
        } else {
            setViewMonth(viewMonth - 1);
        }
    }

    function goNextMonth() {
        if (!canGoNextMonth) {
            return;
        }
        if (viewMonth === 12) {
            setViewYear(viewYear + 1);
            setViewMonth(1);
        } else {
            setViewMonth(viewMonth + 1);
        }
    }

    function goPrevYear() {
        if (!canGoPrevYear) {
            return;
        }
        const clamped = clampViewYearMonth(viewYear - 1, viewMonth, minParts, maxParts);
        setViewYear(clamped.year);
        setViewMonth(clamped.month);
    }

    function goNextYear() {
        if (!canGoNextYear) {
            return;
        }
        const clamped = clampViewYearMonth(viewYear + 1, viewMonth, minParts, maxParts);
        setViewYear(clamped.year);
        setViewMonth(clamped.month);
    }

    function handleMonthSelect(nextMonth: number) {
        const clamped = clampViewYearMonth(viewYear, nextMonth, minParts, maxParts);
        setViewYear(clamped.year);
        setViewMonth(clamped.month);
        setPanelMode('day');
    }

    function handleYearSelect(nextYear: number) {
        const clamped = clampViewYearMonth(nextYear, viewMonth, minParts, maxParts);
        setViewYear(clamped.year);
        setViewMonth(clamped.month);
        setPanelMode('day');
    }

    const daysInMonth = getDaysInMonth(viewYear, viewMonth);
    const firstWeekday = getFirstWeekdayOfMonth(viewYear, viewMonth);

    const canPickToday = Boolean(
        effectiveTodayIso && (!effectiveMaxIso || effectiveTodayIso <= effectiveMaxIso) && effectiveTodayIso >= minIso,
    );

    const footerHint =
        maxDateHint ??
        (!allowFuture && effectiveMaxIso === effectiveTodayIso
            ? 'Future dates disabled'
            : maxParts
              ? `Latest: ${formatDisplayDate(maxParts)}`
              : undefined);

    const showErrorBorder = hasError || Boolean(inlineError);

    return (
        <div ref={containerRef} onBlur={handleContainerBlur} className="relative">
            <input type="hidden" name={name} value={selectedIso} />

            <div
                className={`flex items-center rounded-xl border bg-zinc-900 transition focus-within:border-rose-500 ${
                    showErrorBorder ? 'border-rose-500/70' : 'border-zinc-800 hover:border-zinc-700'
                }`}
            >
                <input
                    ref={inputRef}
                    id={id}
                    type="text"
                    required={required}
                    disabled={disabled}
                    autoComplete={autoComplete}
                    placeholder={placeholder}
                    value={inputText}
                    aria-invalid={showErrorBorder || undefined}
                    aria-describedby={ariaDescribedBy}
                    onFocus={() => setIsFocused(true)}
                    onClick={() => {
                        if (!isOpen) {
                            openCalendar();
                        }
                    }}
                    onChange={(event) => handleInputChange(event.target.value)}
                    onBlur={handleInputBlur}
                    onKeyDown={handleInputKeyDown}
                    className="w-full min-w-0 bg-transparent px-3.5 py-2.5 text-sm text-white placeholder:text-zinc-500 focus:outline-none disabled:cursor-not-allowed disabled:opacity-60"
                />

                {inputText !== '' && !disabled && (
                    <button
                        type="button"
                        aria-label="Clear date"
                        onClick={handleClear}
                        className="mr-1 flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-zinc-400 transition hover:bg-zinc-800 hover:text-zinc-100 focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-500"
                    >
                        <svg
                            viewBox="0 0 16 16"
                            fill="none"
                            aria-hidden="true"
                            className="h-3.5 w-3.5"
                            stroke="currentColor"
                            strokeWidth={1.75}
                        >
                            <path strokeLinecap="round" d="M4.5 4.5l7 7M11.5 4.5l-7 7" />
                        </svg>
                    </button>
                )}

                <button
                    type="button"
                    disabled={disabled}
                    aria-label="Open calendar date picker"
                    aria-haspopup="dialog"
                    aria-expanded={isOpen}
                    aria-controls={popoverId}
                    onClick={() => {
                        if (isOpen) {
                            closeCalendar();
                        } else {
                            openCalendar();
                        }
                    }}
                    className={`mr-1.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border transition focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-500 disabled:cursor-not-allowed disabled:opacity-50 ${
                        isOpen
                            ? 'border-rose-500/50 bg-rose-500/15 text-rose-300'
                            : 'border-zinc-700/80 bg-zinc-800/90 text-zinc-100 hover:border-zinc-600 hover:bg-zinc-700 hover:text-white'
                    }`}
                >
                    <svg
                        viewBox="0 0 20 20"
                        fill="none"
                        aria-hidden="true"
                        className="h-4 w-4"
                        stroke="currentColor"
                        strokeWidth={1.75}
                    >
                        <rect x="3" y="4.5" width="14" height="12.5" rx="2.25" />
                        <path strokeLinecap="round" d="M6.5 2.75v3M13.5 2.75v3M3 8.5h14" />
                        <circle cx="7" cy="11.75" r="0.85" fill="currentColor" stroke="none" />
                        <circle cx="10" cy="11.75" r="0.85" fill="currentColor" stroke="none" />
                        <circle cx="13" cy="11.75" r="0.85" fill="currentColor" stroke="none" />
                    </svg>
                </button>
            </div>

            {inlineError && (
                <p role="alert" className="mt-1.5 text-xs text-rose-400">
                    {inlineError}
                </p>
            )}

            {isOpen && (
                <div
                    id={popoverId}
                    role="dialog"
                    aria-label="Choose date"
                    className="absolute right-0 left-0 z-50 mt-2 rounded-2xl border border-zinc-700/90 bg-zinc-900 p-3.5 shadow-2xl shadow-black/75"
                >
                    <div className="mb-3 flex items-center justify-between gap-2">
                        <button
                            type="button"
                            aria-label={panelMode === 'month' ? 'Previous year' : 'Previous month'}
                            disabled={
                                panelMode === 'year' || (panelMode === 'month' ? !canGoPrevYear : !canGoPrevMonth)
                            }
                            onClick={panelMode === 'month' ? goPrevYear : goPrevMonth}
                            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-950 text-zinc-200 transition hover:border-zinc-700 hover:bg-zinc-800 hover:text-white disabled:cursor-not-allowed disabled:opacity-35"
                        >
                            <svg
                                viewBox="0 0 16 16"
                                fill="none"
                                aria-hidden="true"
                                className="h-4 w-4"
                                stroke="currentColor"
                                strokeWidth={1.75}
                            >
                                <path strokeLinecap="round" strokeLinejoin="round" d="M10 3.5L5.5 8 10 12.5" />
                            </svg>
                        </button>

                        <div className="flex min-w-0 flex-1 items-center justify-center gap-1.5">
                            <button
                                type="button"
                                aria-label="Month"
                                aria-expanded={panelMode === 'month'}
                                onClick={() => setPanelMode((current) => (current === 'month' ? 'day' : 'month'))}
                                className={`flex min-w-0 flex-1 cursor-pointer items-center justify-between gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-500 ${
                                    panelMode === 'month'
                                        ? 'border-rose-500/60 bg-rose-500/15 text-rose-200'
                                        : 'border-zinc-700 bg-zinc-950 text-zinc-100 hover:border-zinc-600 hover:bg-zinc-800 hover:text-white'
                                }`}
                            >
                                <span className="truncate">{MONTH_NAMES[viewMonth - 1]}</span>
                                <svg
                                    viewBox="0 0 16 16"
                                    fill="none"
                                    aria-hidden="true"
                                    className={`h-3.5 w-3.5 shrink-0 transition-transform ${
                                        panelMode === 'month' ? 'rotate-180 text-rose-300' : 'text-zinc-400'
                                    }`}
                                    stroke="currentColor"
                                    strokeWidth={1.75}
                                >
                                    <path strokeLinecap="round" strokeLinejoin="round" d="M4 6l4 4 4-4" />
                                </svg>
                            </button>

                            <button
                                type="button"
                                aria-label="Year"
                                aria-expanded={panelMode === 'year'}
                                onClick={() => setPanelMode((current) => (current === 'year' ? 'day' : 'year'))}
                                className={`flex w-20 shrink-0 cursor-pointer items-center justify-between gap-1 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-500 ${
                                    panelMode === 'year'
                                        ? 'border-rose-500/60 bg-rose-500/15 text-rose-200'
                                        : 'border-zinc-700 bg-zinc-950 text-zinc-100 hover:border-zinc-600 hover:bg-zinc-800 hover:text-white'
                                }`}
                            >
                                <span>{viewYear}</span>
                                <svg
                                    viewBox="0 0 16 16"
                                    fill="none"
                                    aria-hidden="true"
                                    className={`h-3.5 w-3.5 shrink-0 transition-transform ${
                                        panelMode === 'year' ? 'rotate-180 text-rose-300' : 'text-zinc-400'
                                    }`}
                                    stroke="currentColor"
                                    strokeWidth={1.75}
                                >
                                    <path strokeLinecap="round" strokeLinejoin="round" d="M4 6l4 4 4-4" />
                                </svg>
                            </button>
                        </div>

                        <button
                            type="button"
                            aria-label={panelMode === 'month' ? 'Next year' : 'Next month'}
                            disabled={
                                panelMode === 'year' || (panelMode === 'month' ? !canGoNextYear : !canGoNextMonth)
                            }
                            onClick={panelMode === 'month' ? goNextYear : goNextMonth}
                            className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-zinc-800 bg-zinc-950 text-zinc-200 transition hover:border-zinc-700 hover:bg-zinc-800 hover:text-white disabled:cursor-not-allowed disabled:opacity-35"
                        >
                            <svg
                                viewBox="0 0 16 16"
                                fill="none"
                                aria-hidden="true"
                                className="h-4 w-4"
                                stroke="currentColor"
                                strokeWidth={1.75}
                            >
                                <path strokeLinecap="round" strokeLinejoin="round" d="M6 3.5L10.5 8 6 12.5" />
                            </svg>
                        </button>
                    </div>

                    {panelMode === 'month' && (
                        <div className="grid grid-cols-3 gap-2" role="listbox" aria-label="Choose month">
                            {MONTH_NAMES.map((label, index) => {
                                const monthNumber = index + 1;
                                const isBeforeMin =
                                    compareYearMonth(viewYear, monthNumber, minParts.year, minParts.month) < 0;
                                const isAfterMax =
                                    Boolean(maxParts) &&
                                    compareYearMonth(viewYear, monthNumber, maxParts!.year, maxParts!.month) > 0;
                                const isDisabled = isBeforeMin || isAfterMax;
                                const isSelectedMonth = viewMonth === monthNumber;
                                const isHoveredMonth = hoveredMonth === monthNumber && !isDisabled;

                                return (
                                    <button
                                        key={label}
                                        type="button"
                                        role="option"
                                        aria-selected={isSelectedMonth}
                                        disabled={isDisabled}
                                        data-month={monthNumber}
                                        data-hovered={isHoveredMonth ? 'true' : undefined}
                                        onPointerEnter={(event) => {
                                            if (event.pointerType !== 'touch' && !isDisabled) {
                                                setHoveredMonth(monthNumber);
                                            }
                                        }}
                                        onPointerLeave={() => {
                                            setHoveredMonth((current) => (current === monthNumber ? null : current));
                                        }}
                                        onClick={() => handleMonthSelect(monthNumber)}
                                        className={`flex h-10 items-center justify-center rounded-xl border px-2 text-xs font-medium transition focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-500 ${
                                            isSelectedMonth
                                                ? isHoveredMonth
                                                    ? 'cursor-pointer border-rose-400 bg-rose-400 font-semibold text-white shadow-sm shadow-rose-500/40'
                                                    : 'cursor-pointer border-rose-500 bg-rose-500 font-semibold text-white shadow-sm shadow-rose-500/30 hover:bg-rose-400'
                                                : isDisabled
                                                  ? 'cursor-not-allowed border-transparent bg-zinc-950/30 text-zinc-600 opacity-35'
                                                  : isHoveredMonth
                                                    ? 'cursor-pointer border-rose-400/80 bg-rose-500/25 text-white ring-1 ring-rose-500/50'
                                                    : 'cursor-pointer border-zinc-800 bg-zinc-950/80 text-zinc-200 hover:border-rose-400/80 hover:bg-rose-500/25 hover:text-white hover:ring-1 hover:ring-rose-500/50'
                                        }`}
                                    >
                                        {label}
                                    </button>
                                );
                            })}
                        </div>
                    )}

                    {panelMode === 'year' && (
                        <div
                            className="grid max-h-56 grid-cols-4 gap-1.5 overflow-y-auto pr-1"
                            role="listbox"
                            aria-label="Choose year"
                        >
                            {yearOptions.map((year) => {
                                const isSelectedYear = viewYear === year;
                                const isHoveredYear = hoveredYear === year;

                                return (
                                    <button
                                        key={year}
                                        ref={isSelectedYear ? activeYearButtonRef : undefined}
                                        type="button"
                                        role="option"
                                        aria-selected={isSelectedYear}
                                        data-year={year}
                                        data-hovered={isHoveredYear ? 'true' : undefined}
                                        onPointerEnter={(event) => {
                                            if (event.pointerType !== 'touch') {
                                                setHoveredYear(year);
                                            }
                                        }}
                                        onPointerLeave={() => {
                                            setHoveredYear((current) => (current === year ? null : current));
                                        }}
                                        onClick={() => handleYearSelect(year)}
                                        className={`flex h-9 cursor-pointer items-center justify-center rounded-lg border text-xs font-medium transition focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-500 ${
                                            isSelectedYear
                                                ? isHoveredYear
                                                    ? 'border-rose-400 bg-rose-400 font-semibold text-white shadow-sm shadow-rose-500/40'
                                                    : 'border-rose-500 bg-rose-500 font-semibold text-white shadow-sm shadow-rose-500/30 hover:bg-rose-400'
                                                : isHoveredYear
                                                  ? 'border-rose-400/80 bg-rose-500/25 text-white ring-1 ring-rose-500/50'
                                                  : 'border-zinc-800 bg-zinc-950/80 text-zinc-200 hover:border-rose-400/80 hover:bg-rose-500/25 hover:text-white hover:ring-1 hover:ring-rose-500/50'
                                        }`}
                                    >
                                        {year}
                                    </button>
                                );
                            })}
                        </div>
                    )}

                    {panelMode === 'day' && (
                        <>
                            <div className="mb-1.5 grid grid-cols-7 text-center">
                                {WEEKDAY_LABELS.map((dayLabel) => (
                                    <span key={dayLabel} className="py-1 text-[11px] font-medium text-zinc-400">
                                        {dayLabel}
                                    </span>
                                ))}
                            </div>

                            <div
                                className="grid grid-cols-7 gap-1"
                                role="grid"
                                aria-label={`${MONTH_NAMES[viewMonth - 1]} ${viewYear}`}
                            >
                                {Array.from({ length: firstWeekday }).map((_, index) => (
                                    <div key={`empty-${index}`} aria-hidden="true" className="h-9" />
                                ))}

                                {Array.from({ length: daysInMonth }, (_, index) => {
                                    const day = index + 1;
                                    const dayParts: DateParts = { year: viewYear, month: viewMonth, day };
                                    const dayIso = formatIsoDate(dayParts);
                                    const isDisabled =
                                        (Boolean(effectiveMaxIso) && dayIso > effectiveMaxIso) || dayIso < minIso;
                                    const isSelected = selectedIso === dayIso;
                                    const isToday = effectiveTodayIso === dayIso;

                                    return (
                                        <button
                                            key={dayIso}
                                            type="button"
                                            disabled={isDisabled}
                                            aria-label={formatDisplayDate(dayParts)}
                                            aria-pressed={isSelected}
                                            data-date={dayIso}
                                            onClick={() => handleSelectDay(day)}
                                            className={`flex h-9 w-full items-center justify-center rounded-lg border text-xs font-medium transition focus:outline-none focus-visible:ring-2 focus-visible:ring-rose-500 ${
                                                isSelected
                                                    ? 'border-rose-500 bg-rose-500 font-semibold text-white shadow-sm shadow-rose-500/30'
                                                    : isDisabled
                                                      ? 'cursor-not-allowed border-transparent text-zinc-600 opacity-35'
                                                      : isToday
                                                        ? 'cursor-pointer border-zinc-500 bg-zinc-800/80 text-white hover:border-rose-500/60 hover:bg-rose-500/20'
                                                        : 'cursor-pointer border-transparent text-zinc-100 hover:border-rose-500/60 hover:bg-rose-500/20 hover:text-white'
                                            }`}
                                        >
                                            {day}
                                        </button>
                                    );
                                })}
                            </div>
                        </>
                    )}

                    <div className="mt-3 flex items-center justify-between gap-2 border-t border-zinc-800 pt-2.5">
                        <span className="truncate text-[11px] text-zinc-400">{footerHint ?? ''}</span>
                        <div className="flex shrink-0 items-center gap-1.5">
                            {canPickToday && (
                                <button
                                    type="button"
                                    onClick={() => {
                                        const todayParts = parseIsoDate(effectiveTodayIso);
                                        if (!todayParts) {
                                            return;
                                        }
                                        setViewYear(todayParts.year);
                                        setViewMonth(todayParts.month);
                                        updateSelectedIso(effectiveTodayIso);
                                        setInputText(formatDisplayDate(todayParts));
                                        setValidationMessage(null);
                                        closeCalendar();
                                    }}
                                    className="rounded-lg border border-zinc-700 bg-zinc-800/80 px-2.5 py-1 text-[11px] font-medium text-zinc-200 transition hover:border-zinc-600 hover:bg-zinc-700 hover:text-white"
                                >
                                    Today
                                </button>
                            )}
                            <button
                                type="button"
                                onClick={closeCalendar}
                                className="rounded-lg px-2 py-1 text-[11px] font-medium text-zinc-400 transition hover:bg-zinc-800 hover:text-zinc-100"
                            >
                                Done
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
