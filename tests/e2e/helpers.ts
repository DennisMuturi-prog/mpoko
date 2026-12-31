import { type Browser, type BrowserContext, expect, type Page } from '@playwright/test';

export const BASE_URL = process.env.E2E_BASE_URL || 'http://127.0.0.1:8123';

export const NAIROBI_WORKER_COORDS = {
    latitude: -1.2921,
    longitude: 36.8219,
} as const;

export const NAIROBI_ENJOYER_COORDS = {
    latitude: -1.296,
    longitude: 36.825,
} as const;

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

export interface RegisterAccountInput {
    role: 'sex_worker' | 'sex_enjoyer';
    displayName: string;
    email: string;
    dateOfBirth?: string;
    password?: string;
}

export async function registerAccount(page: Page, input: RegisterAccountInput): Promise<void> {
    const password = input.password ?? 'MpokoTestPass!123';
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

export interface WorkerProfileSetupInput {
    bio: string;
    serviceName?: string;
    rateKes: number;
}

export async function verifyWorkerAndCompleteProfile(page: Page, input: WorkerProfileSetupInput): Promise<void> {
    const serviceName = input.serviceName ?? 'Short Time';

    // Complete local Fake Verification (18+).
    await page.getByRole('button', { name: 'Start Verification' }).click();
    await expect(page).toHaveURL(/\/worker\/verification\/fake/);
    await page.getByRole('button', { name: 'Approve (18+)' }).click();
    await expect(page).toHaveURL(/\/worker$/);
    await expect(page.getByText('Identity and 18+ Verification passed', { exact: true })).toBeVisible();

    // Complete profile bio, Service + KES Rate, and Scan Cover photo.
    await page.goto('/worker/profile');
    await page.fill('#bio', input.bio);
    await page.getByRole('button', { name: 'Save Profile' }).click();
    await expect(page.getByRole('status')).toBeVisible();

    const serviceRow = page.locator('label', { hasText: serviceName }).first();
    await serviceRow.locator('input[type="checkbox"]').check();
    const rateInput = page.locator('input[id^="service-rate-"]').first();
    await rateInput.fill(String(input.rateKes));
    await page.getByRole('button', { name: 'Save Services & Rates' }).click();
    await expect(page.getByRole('status')).toBeVisible();

    await page.locator('#gallery-photo-upload').setInputFiles({
        name: 'cover.png',
        mimeType: 'image/png',
        buffer: createValidPngBuffer(),
    });
    await page.getByRole('button', { name: 'Upload Photo' }).click();
    await expect(page.getByText('Scan Cover', { exact: true })).toBeVisible();
}

export async function goOnlineFromWorkerDashboard(page: Page): Promise<void> {
    await page.goto('/worker');
    await page.getByRole('button', { name: 'Go Online' }).click();
    await expect(page.getByRole('button', { name: 'Go Offline' })).toBeVisible();
}
