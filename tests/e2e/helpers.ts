import { randomBytes } from 'node:crypto';
import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';

import { type Browser, type BrowserContext, expect, type Page } from '@playwright/test';

export const BASE_URL = process.env.E2E_BASE_URL || 'http://127.0.0.1:8123';

export const E2E_ACCOUNTS_PATH = resolve(process.cwd(), 'tests/e2e/.e2e-accounts.json');

export const NAIROBI_WORKER_COORDS = {
    latitude: -1.2921,
    longitude: 36.8219,
} as const;

export const NAIROBI_ENJOYER_COORDS = {
    latitude: -1.296,
    longitude: 36.825,
} as const;

export interface E2EAccountCredential {
    slot: number;
    display_name: string;
    email: string;
    password: string;
    role: 'sex_worker' | 'sex_enjoyer';
    date_of_birth: string;
    verified?: boolean;
    location_name?: string;
    latitude?: number;
    longitude?: number;
}

export interface E2ECredentialsFile {
    workers: E2EAccountCredential[];
    enjoyers: E2EAccountCredential[];
}

// Standard 1x1 opaque PNG (valid IHDR/IDAT/IEND with valid CRCs; passes Go png.Decode).
const VALID_PNG_BASE64 =
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFBQIAX8jx0gAAAABJRU5ErkJggg==';

export function createValidPngBuffer(): Buffer {
    return Buffer.from(VALID_PNG_BASE64, 'base64');
}

export function createRunId(prefix: string): string {
    const suffix = `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`;
    return `${prefix}-${suffix}`;
}

export function createTestPassword(): string {
    return process.env.E2E_TEST_PASSWORD ?? `${randomBytes(12).toString('base64url')}!A1`;
}

let cachedCredentials: E2ECredentialsFile | null = null;

export function getE2ECredentials(): E2ECredentialsFile {
    if (cachedCredentials) {
        return cachedCredentials;
    }

    if (!existsSync(E2E_ACCOUNTS_PATH)) {
        throw new Error(
            `Missing ${E2E_ACCOUNTS_PATH}. Run "go run . e2e:prepare" or "npm run test:e2e" to generate reusable E2E accounts.`,
        );
    }

    const parsed = JSON.parse(readFileSync(E2E_ACCOUNTS_PATH, 'utf8')) as E2ECredentialsFile;
    if (!Array.isArray(parsed.workers) || parsed.workers.length === 0) {
        throw new Error(`Invalid E2E credentials file at ${E2E_ACCOUNTS_PATH}: expected workers array.`);
    }
    if (!Array.isArray(parsed.enjoyers) || parsed.enjoyers.length === 0) {
        throw new Error(`Invalid E2E credentials file at ${E2E_ACCOUNTS_PATH}: expected enjoyers array.`);
    }

    cachedCredentials = parsed;
    return parsed;
}

export function getWorkerAccount(slot: number): E2EAccountCredential {
    const creds = getE2ECredentials();
    const account = creds.workers.find((item) => item.slot === slot);
    if (!account) {
        throw new Error(`No pre-determined Sex Worker account found for slot ${slot} in ${E2E_ACCOUNTS_PATH}.`);
    }
    return account;
}

export function getWorkerCoords(worker: E2EAccountCredential): { latitude: number; longitude: number } {
    if (typeof worker.latitude === 'number' && typeof worker.longitude === 'number') {
        return { latitude: worker.latitude, longitude: worker.longitude };
    }
    return { ...NAIROBI_WORKER_COORDS };
}

export function getNearbyEnjoyerCoords(worker: E2EAccountCredential): { latitude: number; longitude: number } {
    const coords = getWorkerCoords(worker);
    return {
        latitude: Number((coords.latitude - 0.0035).toFixed(4)),
        longitude: Number((coords.longitude + 0.003).toFixed(4)),
    };
}

export function getEnjoyerAccount(slot: number): E2EAccountCredential {
    const creds = getE2ECredentials();
    const account = creds.enjoyers.find((item) => item.slot === slot);
    if (!account) {
        throw new Error(`No pre-determined Sex Enjoyer account found for slot ${slot} in ${E2E_ACCOUNTS_PATH}.`);
    }
    return account;
}

async function stubMapTiles(context: BrowserContext): Promise<void> {
    const tileBody = createValidPngBuffer();
    await context.route('https://*.tile.openstreetmap.org/**', async (route) => {
        await route.fulfill({
            status: 200,
            contentType: 'image/png',
            body: tileBody,
        });
    });
}

export async function createMobileContext(
    browser: Browser,
    coords?: { latitude: number; longitude: number },
): Promise<BrowserContext> {
    const context = await browser.newContext({
        baseURL: BASE_URL,
        viewport: { width: 390, height: 844 },
        hasTouch: true,
        isMobile: true,
        permissions: coords ? ['geolocation'] : [],
        geolocation: coords,
    });

    await stubMapTiles(context);
    return context;
}

export async function createDeniedGeolocationContext(browser: Browser): Promise<BrowserContext> {
    const context = await browser.newContext({
        baseURL: BASE_URL,
        viewport: { width: 390, height: 844 },
        hasTouch: true,
        isMobile: true,
    });

    await context.addInitScript(() => {
        const deniedError = {
            code: 1,
            PERMISSION_DENIED: 1,
            POSITION_UNAVAILABLE: 2,
            TIMEOUT: 3,
            message: 'User denied Geolocation',
        };

        const deniedGeolocation = {
            getCurrentPosition: (_success: PositionCallback, error?: PositionErrorCallback | null) => {
                if (error) {
                    setTimeout(() => error(deniedError as GeolocationPositionError), 0);
                }
            },
            watchPosition: (_success: PositionCallback, error?: PositionErrorCallback | null) => {
                if (error) {
                    setTimeout(() => error(deniedError as GeolocationPositionError), 0);
                }
                return 1;
            },
            clearWatch: () => {},
        };

        Object.defineProperty(navigator, 'geolocation', {
            configurable: true,
            value: deniedGeolocation,
        });
    });

    await stubMapTiles(context);
    return context;
}

export function waitForChannelAuth(page: Page, channelPrefix: string): Promise<void> {
    return page
        .waitForResponse(async (response) => {
            if (!response.url().includes('/broadcasting/auth') || response.status() !== 200) {
                return false;
            }
            try {
                const body = response.request().postDataJSON() as { channel_name?: string } | null;
                return Boolean(body?.channel_name?.startsWith(channelPrefix));
            } catch {
                return false;
            }
        })
        .then(async () => {
            // Allow Pusher to deliver the signed subscribe frame to local Reverb.
            await page.waitForTimeout(200);
        });
}

export async function loginAccount(
    page: Page,
    account: Pick<E2EAccountCredential, 'email' | 'password' | 'role'>,
): Promise<void> {
    await page.goto('/login');
    await page.fill('#email', account.email);
    await page.fill('#password', account.password);
    await page.getByRole('button', { name: 'Sign In' }).click();

    const expectedPath = account.role === 'sex_worker' ? /\/worker$/ : /\/scan/;
    await expect(page).toHaveURL(expectedPath);
}

export interface RegisterAccountInput {
    role: 'sex_worker' | 'sex_enjoyer';
    displayName: string;
    email: string;
    dateOfBirth?: string;
    password?: string;
}

export async function registerAccount(page: Page, input: RegisterAccountInput): Promise<void> {
    const password = input.password ?? createTestPassword();
    const dob = input.dateOfBirth ?? '1997-05-14';

    await page.goto('/register');
    await page.locator(`input[name="role"][value="${input.role}"]`).check();
    await page.fill('#display_name', input.displayName);
    await page.fill('#date_of_birth', dob);
    await page.fill('#email', input.email);
    await page.fill('#password', password);
    await page.fill('#password_confirmation', password);
    await page.getByRole('button', { name: 'Create Account' }).click();

    const expectedPath = input.role === 'sex_worker' ? /\/worker$/ : /\/scan/;
    await expect(page).toHaveURL(expectedPath);
}

export interface WorkerServiceSetup {
    name: string;
    rateKes: number;
}

export interface WorkerProfileSetupInput {
    displayName?: string;
    bio: string;
    serviceName?: string;
    rateKes?: number;
    services?: WorkerServiceSetup[];
}

export async function configureWorkerProfile(page: Page, input: WorkerProfileSetupInput): Promise<void> {
    const configuredServices: WorkerServiceSetup[] =
        input.services && input.services.length > 0
            ? input.services
            : [{ name: input.serviceName ?? 'Short Time', rateKes: input.rateKes ?? 3500 }];

    const desiredByName = new Map<string, number>(configuredServices.map((item) => [item.name.trim(), item.rateKes]));

    await page.goto('/worker/profile');
    if (input.displayName !== undefined) {
        await page.fill('#display_name', input.displayName);
    }
    await page.fill('#bio', input.bio);
    await page.getByRole('button', { name: 'Save Profile' }).click();
    await expect(page.getByRole('status')).toBeVisible();

    const serviceCards = page.locator('form div.rounded-xl').filter({ has: page.locator('input[type="checkbox"]') });
    const cardCount = await serviceCards.count();

    for (let i = 0; i < cardCount; i++) {
        const card = serviceCards.nth(i);
        const name = ((await card.locator('label span').first().innerText()) ?? '').trim();
        const checkbox = card.locator('input[type="checkbox"]');
        const desiredRate = desiredByName.get(name);

        if (desiredRate !== undefined) {
            await checkbox.check();
            await card.locator('input[id^="service-rate-"]').fill(String(desiredRate));
        } else if (await checkbox.isChecked()) {
            await checkbox.uncheck();
        }
    }

    await page.getByRole('button', { name: 'Save Services & Rates' }).click();
    await expect(page.getByRole('status')).toBeVisible();

    const scanCoverBadge = page.getByText('Scan Cover', { exact: true });
    if ((await scanCoverBadge.count()) === 0) {
        await page.locator('#gallery-photo-upload').setInputFiles({
            name: 'cover.png',
            mimeType: 'image/png',
            buffer: createValidPngBuffer(),
        });
        await page.getByRole('button', { name: 'Upload Photo' }).click();
        await expect(scanCoverBadge).toBeVisible();
    }
}

export async function verifyWorkerAndCompleteProfile(page: Page, input: WorkerProfileSetupInput): Promise<void> {
    // Complete local Fake Verification (18+) if the account is not already verified.
    const startVerificationBtn = page.getByRole('button', { name: 'Start Verification' });
    if ((await startVerificationBtn.count()) > 0) {
        await startVerificationBtn.click();
        await expect(page).toHaveURL(/\/worker\/verification\/fake/);
        await page.getByRole('button', { name: 'Approve (18+)' }).click();
        await expect(page).toHaveURL(/\/worker$/);
        await expect(page.getByText('Verification approved. You are now Verified.', { exact: true })).toBeVisible();
        await expect(startVerificationBtn).toHaveCount(0);
    }

    await configureWorkerProfile(page, input);
}

export async function goOnlineFromWorkerDashboard(page: Page): Promise<void> {
    await page.goto('/worker');
    const goOfflineBtn = page.getByRole('button', { name: 'Go Offline' });
    if ((await goOfflineBtn.count()) > 0) {
        return;
    }

    await page.getByRole('button', { name: 'Go Online' }).click();
    await expect(goOfflineBtn).toBeVisible();
}

export async function goOfflineFromWorkerDashboard(page: Page): Promise<void> {
    try {
        await page.goto('/worker');
        const goOfflineBtn = page.getByRole('button', { name: 'Go Offline' });
        if ((await goOfflineBtn.count()) > 0) {
            await goOfflineBtn.click();
            await expect(page.getByRole('button', { name: 'Go Online' })).toBeVisible();
        }
    } catch {
        // Ignore teardown failures if the test already failed or closed the page.
    }
}
