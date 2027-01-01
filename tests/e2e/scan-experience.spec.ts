import { expect, test } from '@playwright/test';

import {
    configureWorkerProfile,
    createDeniedGeolocationContext,
    createMobileContext,
    getEnjoyerAccount,
    getNearbyEnjoyerCoords,
    getWorkerAccount,
    getWorkerCoords,
    goOnlineFromWorkerDashboard,
    loginAccount,
} from './helpers';

const MOMBASA_REMOTE_COORDS = {
    latitude: -4.0435,
    longitude: 39.6682,
} as const;

test('authenticated users visiting / redirect directly to their role home without a Continue as page', async ({
    browser,
}) => {
    const enjoyer = getEnjoyerAccount(5);
    const worker = getWorkerAccount(5);

    const enjoyerContext = await createDeniedGeolocationContext(browser);
    const workerContext = await createDeniedGeolocationContext(browser);

    try {
        const enjoyerPage = await enjoyerContext.newPage();
        await loginAccount(enjoyerPage, enjoyer);

        await enjoyerPage.goto('/');
        await expect(enjoyerPage).toHaveURL(/\/scan$/);
        await expect(enjoyerPage.getByText(/Continue as/i)).toHaveCount(0);
        await expect(enjoyerPage.getByRole('button', { name: 'Scan Local Area' })).toBeVisible();

        const workerPage = await workerContext.newPage();
        await loginAccount(workerPage, worker);

        await workerPage.goto('/');
        await expect(workerPage).toHaveURL(/\/worker$/);
        await expect(workerPage.getByText(/Continue as/i)).toHaveCount(0);
        await expect(workerPage.getByRole('button', { name: /Go Online|Go Offline/ })).toBeVisible();
    } finally {
        await enjoyerContext.close();
        await workerContext.close();
    }
});

test('map-first Scan experience on mobile shows avatar markers, docked preview, Map/List toggle, Refresh feedback, and max Rate filter recovery', async ({
    browser,
}) => {
    const worker = getWorkerAccount(2);
    const enjoyer = getEnjoyerAccount(2);
    const workerDisplayName = worker.display_name;
    const workerCoords = getWorkerCoords(worker);
    const enjoyerCoords = getNearbyEnjoyerCoords(worker);

    const workerContext = await createMobileContext(browser, workerCoords);
    const enjoyerContext = await createMobileContext(browser, enjoyerCoords);
    const workerPage = await workerContext.newPage();
    const enjoyerPage = await enjoyerContext.newPage();

    try {
        // Set up a verified Online Sex Worker nearby.
        await loginAccount(workerPage, worker);
        await configureWorkerProfile(workerPage, {
            bio: 'Friendly outcall companionship in Nairobi.',
            services: [
                { name: 'Short Time', rateKes: 3500 },
                { name: 'Massage', rateKes: 2500 },
            ],
        });
        await goOnlineFromWorkerDashboard(workerPage);

        // Sign in a Sex Enjoyer on a 390x844 mobile viewport -> auto-Scans directly into Map-First view.
        await loginAccount(enjoyerPage, enjoyer);

        await expect(enjoyerPage).toHaveURL(/\/scan\?.*lat=/);

        const fuzzyMap = enjoyerPage.locator('[aria-label="Fuzzy Scan overview map"]');
        await expect(fuzzyMap).toBeVisible();
        await expect(enjoyerPage.getByText(/Online within 10 km/i)).toBeVisible();
        await expect(enjoyerPage.getByText(/Approximate locations/i)).toBeVisible();

        // Verify prominent "You" marker, recenter control, and zero proximity circle overlays.
        const youMarker = fuzzyMap.getByRole('img', { name: 'Your location' });
        await expect(youMarker).toBeVisible();
        await expect(youMarker).toContainText('You');
        const centerOnYouBtn = enjoyerPage.getByRole('button', { name: 'Center map on your location' });
        await expect(centerOnYouBtn).toBeVisible();
        await expect(fuzzyMap.locator('.leaflet-overlay-pane path')).toHaveCount(0);
        await expect(fuzzyMap.locator('.leaflet-overlay-pane canvas')).toHaveCount(0);

        // Verify prominent mobile map sizing and zero horizontal scroll overflow on 390x844.
        const layoutMetrics = await enjoyerPage.evaluate(() => ({
            innerWidth: window.innerWidth,
            scrollWidth: document.documentElement.scrollWidth,
        }));
        expect(layoutMetrics.scrollWidth).toBeLessThanOrEqual(layoutMetrics.innerWidth);

        const mapBox = await fuzzyMap.boundingBox();
        expect(mapBox).not.toBeNull();
        expect(mapBox!.width).toBeGreaterThanOrEqual(360);
        expect(mapBox!.height).toBeGreaterThanOrEqual(350);

        // Tap the Sex Worker's avatar marker on the map -> docked bottom preview card opens.
        const workerMarker = fuzzyMap.getByRole('button', { name: new RegExp(workerDisplayName) });
        await expect(workerMarker).toBeVisible();
        await expect(workerMarker.locator('img')).toHaveCount(1);
        await workerMarker.click();

        const previewCard = enjoyerPage.getByRole('region', { name: `${workerDisplayName} preview` });
        await expect(previewCard).toBeVisible();
        await expect(previewCard).toContainText(workerDisplayName);
        await expect(previewCard).toContainText('Online');
        await expect(previewCard).toContainText(/km away/i);
        await expect(previewCard).toContainText('From KES 2,500');
        const viewProfileLink = previewCard.getByRole('link', { name: 'View Profile' });
        await expect(viewProfileLink).toBeVisible();
        await expect(viewProfileLink).toHaveAttribute('href', /\/workers\/\d+/);

        // Verify exact GPS coordinates of the Sex Worker are never leaked in the Scan DOM.
        const scanDomText = await enjoyerPage.locator('body').innerText();
        expect(scanDomText).not.toContain(String(workerCoords.latitude));
        expect(scanDomText).not.toContain(String(workerCoords.longitude));

        // Close preview card cleanly.
        await previewCard.getByRole('button', { name: 'Close preview' }).click();
        await expect(previewCard).toHaveCount(0);

        // Verify Map / List toggle switches cleanly between List cards and Map-First view.
        const viewModeGroup = enjoyerPage.getByRole('group', { name: 'View mode' });
        const mapToggle = viewModeGroup.getByRole('button', { name: 'Map' });
        const listToggle = viewModeGroup.getByRole('button', { name: 'List' });

        await expect(mapToggle).toHaveAttribute('aria-pressed', 'true');
        await listToggle.click();
        await expect(listToggle).toHaveAttribute('aria-pressed', 'true');
        await expect(fuzzyMap).toHaveCount(0);

        const listCard = enjoyerPage.locator('a', { hasText: workerDisplayName }).first();
        await expect(listCard).toBeVisible();
        await expect(listCard).toContainText(/km away/i);
        await expect(listCard).toContainText('From KES 2,500');

        await mapToggle.click();
        await expect(mapToggle).toHaveAttribute('aria-pressed', 'true');
        await expect(fuzzyMap).toBeVisible();

        // Trigger Refresh and confirm network reload + status communication.
        const refreshResponse = enjoyerPage.waitForResponse(
            (response) => response.url().includes('/scan?') && response.status() === 200,
        );
        await enjoyerPage.getByRole('button', { name: 'Refresh Scan' }).click();
        await refreshResponse;
        await expect(
            enjoyerPage.getByRole('status').filter({ hasText: /Found \d+ Online Sex Workers? within 10 km/i }),
        ).toBeVisible();

        // Apply a restrictive max Rate filter to reach the No Results Found feedback state.
        await enjoyerPage.getByRole('button', { name: /Filters/ }).click();
        await enjoyerPage.fill('#scan-max-rate', '100');
        await enjoyerPage.getByRole('button', { name: 'Apply Filters' }).click();

        await expect(enjoyerPage.getByRole('heading', { name: 'No Online Sex Workers found nearby' })).toBeVisible();
        const feedbackSection = enjoyerPage.locator('section[aria-label="Scan feedback"]');
        await expect(feedbackSection).toContainText('within 10 km');
        await expect(feedbackSection).toContainText('with max Rate KES 100');

        // Tap one-tap suggestion button to remove the max Rate limit and restore Map-First view.
        const removeMaxRateBtn = feedbackSection.getByRole('button', { name: 'Remove max Rate limit' });
        await expect(removeMaxRateBtn).toBeVisible();
        await removeMaxRateBtn.click();

        await expect(fuzzyMap).toBeVisible();
        await expect(fuzzyMap.getByRole('button', { name: new RegExp(workerDisplayName) })).toBeVisible();
    } finally {
        await workerContext.close();
        await enjoyerContext.close();
    }
});

test('scanning remote coordinates with zero nearby matches shows clear No Results Found feedback and working Expand radius action', async ({
    browser,
}) => {
    const enjoyer = getEnjoyerAccount(5);
    const enjoyerContext = await createMobileContext(browser, MOMBASA_REMOTE_COORDS);

    try {
        const enjoyerPage = await enjoyerContext.newPage();

        await loginAccount(enjoyerPage, enjoyer);

        await expect(enjoyerPage).toHaveURL(/\/scan\?.*lat=/);
        await expect(enjoyerPage.getByRole('heading', { name: 'No Online Sex Workers found nearby' })).toBeVisible();

        const feedbackSection = enjoyerPage.locator('section[aria-label="Scan feedback"]');
        await expect(feedbackSection).toContainText('within 10 km');
        await expect(feedbackSection).toContainText(/Scanned at/i);

        // Verify zero horizontal scroll overflow on 390x844 mobile viewport.
        const layoutMetrics = await enjoyerPage.evaluate(() => ({
            innerWidth: window.innerWidth,
            scrollWidth: document.documentElement.scrollWidth,
        }));
        expect(layoutMetrics.scrollWidth).toBeLessThanOrEqual(layoutMetrics.innerWidth);

        // One-tap Expand radius to 25 km updates Scan radius and reflects the new scope.
        const expandRadiusBtn = feedbackSection.getByRole('button', { name: 'Expand radius to 25 km' });
        await expect(expandRadiusBtn).toBeVisible();
        await expandRadiusBtn.click();

        await expect(enjoyerPage).toHaveURL(/radius_km=25/);
        await expect(feedbackSection).toContainText('within 25 km');
        await expect(expandRadiusBtn).toHaveCount(0);
        await expect(feedbackSection.getByRole('button', { name: 'Reset all filters' })).toBeVisible();
    } finally {
        await enjoyerContext.close();
    }
});

test('persistent mobile SPA layout keeps header and bottom nav mounted across tab switches and preserves active Scan URL', async ({
    browser,
}) => {
    const worker = getWorkerAccount(6);
    const enjoyer = getEnjoyerAccount(2);
    const workerDisplayName = worker.display_name;

    const workerContext = await createMobileContext(browser, getWorkerCoords(worker));
    const enjoyerContext = await createMobileContext(browser, getNearbyEnjoyerCoords(worker));
    const workerPage = await workerContext.newPage();
    const enjoyerPage = await enjoyerContext.newPage();

    try {
        await loginAccount(workerPage, worker);
        await configureWorkerProfile(workerPage, {
            bio: 'Reliable companionship in Nairobi.',
            services: [{ name: 'Short Time', rateKes: 3500 }],
        });
        await goOnlineFromWorkerDashboard(workerPage);

        await loginAccount(enjoyerPage, enjoyer);

        await expect(enjoyerPage).toHaveURL(/\/scan\?.*lat=/);
        const fuzzyMap = enjoyerPage.locator('[aria-label="Fuzzy Scan overview map"]');
        await expect(fuzzyMap).toBeVisible();
        await expect(fuzzyMap.getByRole('button', { name: new RegExp(workerDisplayName) })).toBeVisible();

        const initialScanUrl = enjoyerPage.url();
        const primaryNav = enjoyerPage.locator('nav[aria-label="Primary navigation"]');
        await expect(primaryNav).toBeVisible();

        // Capture exact DOM node references for <nav> and <header> on window.
        await enjoyerPage.evaluate(() => {
            const nav = document.querySelector('nav[aria-label="Primary navigation"]');
            const header = document.querySelector('header');
            if (!nav || !header) {
                throw new Error('Expected persistent header and primary navigation to be mounted');
            }
            const win = window as unknown as {
                __persistedNav?: Element;
                __persistedHeader?: Element;
            };
            win.__persistedNav = nav;
            win.__persistedHeader = header;
        });

        const assertPersistentShellMounted = async () => {
            const identity = await enjoyerPage.evaluate(() => {
                const win = window as unknown as {
                    __persistedNav?: Element;
                    __persistedHeader?: Element;
                };
                const nav = document.querySelector('nav[aria-label="Primary navigation"]');
                const header = document.querySelector('header');
                return {
                    sameNav: Boolean(win.__persistedNav) && nav === win.__persistedNav && Boolean(nav?.isConnected),
                    sameHeader:
                        Boolean(win.__persistedHeader) &&
                        header === win.__persistedHeader &&
                        Boolean(header?.isConnected),
                };
            });
            expect(identity.sameNav).toBe(true);
            expect(identity.sameHeader).toBe(true);
        };

        // Tap bottom nav Pokes -> /pokes with zero shell remount.
        await primaryNav.getByRole('link', { name: 'Pokes' }).click();
        await expect(enjoyerPage).toHaveURL(/\/pokes$/);
        await expect(primaryNav.getByRole('link', { name: 'Pokes' })).toHaveAttribute('aria-current', 'page');
        await assertPersistentShellMounted();

        // Tap bottom nav Conversations -> /conversations with zero shell remount.
        await primaryNav.getByRole('link', { name: 'Conversations' }).click();
        await expect(enjoyerPage).toHaveURL(/\/conversations$/);
        await expect(primaryNav.getByRole('link', { name: 'Conversations' })).toHaveAttribute('aria-current', 'page');
        await assertPersistentShellMounted();

        // Tap bottom nav Scan -> returns directly to preserved /scan?lat=... Map-First view with zero shell remount.
        await primaryNav.getByRole('link', { name: 'Scan' }).click();
        await expect(enjoyerPage).toHaveURL(initialScanUrl);
        await expect(primaryNav.getByRole('link', { name: 'Scan' })).toHaveAttribute('aria-current', 'page');
        await expect(fuzzyMap).toBeVisible();
        await expect(fuzzyMap.getByRole('button', { name: new RegExp(workerDisplayName) })).toBeVisible();
        await assertPersistentShellMounted();

        const returnedMapBox = await fuzzyMap.boundingBox();
        expect(returnedMapBox).not.toBeNull();
        expect(returnedMapBox!.width).toBeGreaterThanOrEqual(360);
        expect(returnedMapBox!.height).toBeGreaterThanOrEqual(350);

        // Tap a worker marker -> View Profile -> Back to Scan stays client-side (zero full reload),
        // keeps the exact Scan URL, and restores selected worker preview & List mode.
        const markerBtn = fuzzyMap.getByRole('button', { name: new RegExp(workerDisplayName) });
        await markerBtn.click();

        const previewCard = enjoyerPage.getByRole('region', { name: `${workerDisplayName} preview` });
        await expect(previewCard).toBeVisible();

        let fullDocumentReloads = 0;
        enjoyerPage.on('load', () => {
            fullDocumentReloads += 1;
        });

        await previewCard.getByRole('link', { name: 'View Profile' }).click();
        await expect(enjoyerPage).toHaveURL(/\/workers\/\d+\?.*radius_km=10/);
        await expect(enjoyerPage.getByRole('heading', { name: new RegExp(workerDisplayName) })).toBeVisible();

        const headerStillSameOnProfile = await enjoyerPage.evaluate(() => {
            const win = window as unknown as { __persistedHeader?: Element };
            const header = document.querySelector('header');
            return Boolean(win.__persistedHeader) && header === win.__persistedHeader && Boolean(header?.isConnected);
        });
        expect(headerStillSameOnProfile).toBe(true);

        const backToScanLink = enjoyerPage.getByRole('link', { name: /Back to Scan/ });
        await expect(backToScanLink).toHaveAttribute('href', /radius_km=10(?:&|$)/);
        await backToScanLink.click();

        await expect(enjoyerPage).toHaveURL(initialScanUrl);
        await expect(fuzzyMap).toBeVisible();
        await expect(enjoyerPage.getByRole('region', { name: `${workerDisplayName} preview` })).toBeVisible();
        expect(fullDocumentReloads).toBe(0);

        const headerStillSameAfterBack = await enjoyerPage.evaluate(() => {
            const win = window as unknown as { __persistedHeader?: Element };
            const header = document.querySelector('header');
            return Boolean(win.__persistedHeader) && header === win.__persistedHeader && Boolean(header?.isConnected);
        });
        expect(headerStillSameAfterBack).toBe(true);

        // Switch to List view -> View Profile -> Back to Scan restores List view instead of resetting to Map.
        const viewModeGroup = enjoyerPage.getByRole('group', { name: 'View mode' });
        await viewModeGroup.getByRole('button', { name: 'List' }).click();
        await expect(viewModeGroup.getByRole('button', { name: 'List' })).toHaveAttribute('aria-pressed', 'true');

        await enjoyerPage.locator('a', { hasText: workerDisplayName }).first().click();
        await expect(enjoyerPage).toHaveURL(/\/workers\/\d+/);
        await enjoyerPage.getByRole('link', { name: /Back to Scan/ }).click();

        await expect(enjoyerPage).toHaveURL(initialScanUrl);
        await expect(viewModeGroup.getByRole('button', { name: 'List' })).toHaveAttribute('aria-pressed', 'true');
        expect(fullDocumentReloads).toBe(0);
    } finally {
        await workerContext.close();
        await enjoyerContext.close();
    }
});
