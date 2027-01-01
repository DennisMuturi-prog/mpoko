import { expect, test } from '@playwright/test';

import {
    configureWorkerProfile,
    createDeniedGeolocationContext,
    createMobileContext,
    getEnjoyerAccount,
    getWorkerAccount,
    goOfflineFromWorkerDashboard,
    loginAccount,
    NAIROBI_ENJOYER_COORDS,
} from './helpers';

test('location permission asks just-in-time with clear rationale and shows recovery UX when denied', async ({
    browser,
}) => {
    const worker = getWorkerAccount(4);
    const enjoyer = getEnjoyerAccount(4);

    // 1. Verified, profile-complete Sex Worker taps Go Online -> sees rationale modal first -> browser denies -> clear recovery UX.
    const workerContext = await createDeniedGeolocationContext(browser);
    try {
        const workerPage = await workerContext.newPage();

        await loginAccount(workerPage, worker);
        await configureWorkerProfile(workerPage, {
            bio: 'Ready to go Online once location access is granted.',
            serviceName: 'Short Time',
            rateKes: 3000,
        });

        await goOfflineFromWorkerDashboard(workerPage);
        await workerPage.getByRole('button', { name: 'Go Online' }).click();

        const workerModal = workerPage.getByRole('dialog', { name: 'Why Mpoko needs your location' });
        await expect(workerModal).toBeVisible();
        await expect(workerModal).toContainText(/appear in nearby Scans while Online/i);
        await workerModal.getByRole('button', { name: 'Continue & Go Online' }).click();

        const workerAlert = workerPage.getByRole('alert');
        await expect(workerAlert).toBeVisible();
        await expect(workerAlert).toContainText('Location Permission Denied');
        await expect(workerAlert).toContainText(/Location access was denied/i);

        const retryWorkerBtn = workerAlert.getByRole('button', { name: 'Retry Location & Go Online' });
        await expect(retryWorkerBtn).toBeVisible();
        await expect(workerPage.getByText('Offline', { exact: true })).toBeVisible();

        // Triggering Retry re-invokes geolocation directly and keeps clear recovery UX without switching Online.
        await retryWorkerBtn.click();
        await expect(workerAlert).toContainText('Location Permission Denied');
        await expect(workerPage.getByText('Offline', { exact: true })).toBeVisible();
    } finally {
        await workerContext.close();
    }

    // 2. Sex Enjoyer lands on /scan without ambush prompt, taps pulsing Scan Local Area -> sees rationale -> browser denies -> recovery UX.
    const enjoyerContext = await createDeniedGeolocationContext(browser);
    try {
        const enjoyerPage = await enjoyerContext.newPage();

        await loginAccount(enjoyerPage, enjoyer);

        // No ambush alert on initial load before user taps Scan.
        await expect(enjoyerPage.getByRole('alert')).toHaveCount(0);
        await expect(enjoyerPage.getByRole('button', { name: 'Use My Location' })).toHaveCount(0);

        const scanCta = enjoyerPage.getByRole('button', { name: 'Scan Local Area' });
        await expect(scanCta).toBeVisible();
        await expect(scanCta).toHaveClass(/mpoko-scan-pulse-button/);

        await scanCta.click();

        const scanModal = enjoyerPage.getByRole('dialog', { name: 'Why Mpoko needs your location' });
        await expect(scanModal).toBeVisible();
        await expect(scanModal).toContainText(/scan your local area/i);
        await scanModal.getByRole('button', { name: 'Continue & Allow Location' }).click();

        const scanAlert = enjoyerPage.getByRole('alert');
        await expect(scanAlert).toBeVisible();
        await expect(scanAlert).toContainText('Location Permission Denied');
        await expect(scanAlert).toContainText(/Location access was denied/i);

        const retryScanBtn = scanAlert.getByRole('button', { name: 'Retry Location' });
        await expect(retryScanBtn).toBeVisible();

        // Triggering Retry keeps clear denied recovery UX visible.
        await retryScanBtn.click();
        await expect(scanAlert).toContainText('Location Permission Denied');
    } finally {
        await enjoyerContext.close();
    }
});

test('granted location auto-scans without rationale modal and lets Refresh run immediately', async ({ browser }) => {
    const enjoyer = getEnjoyerAccount(5);
    const context = await createMobileContext(browser, NAIROBI_ENJOYER_COORDS);

    try {
        const page = await context.newPage();

        await loginAccount(page, enjoyer);

        await expect(page).toHaveURL(/\/scan\?.*lat=/);
        await expect(page.getByRole('button', { name: 'Use My Location' })).toHaveCount(0);
        await expect(page.getByRole('dialog', { name: 'Why Mpoko needs your location' })).toHaveCount(0);

        const refreshBtn = page.getByRole('button', { name: 'Refresh Scan' });
        await expect(refreshBtn).toBeVisible();

        // Tapping Refresh when already granted runs immediately without showing the rationale modal.
        await refreshBtn.click();
        await expect(page.getByRole('dialog', { name: 'Why Mpoko needs your location' })).toHaveCount(0);
        await expect(page).toHaveURL(/\/scan\?.*lat=/);
    } finally {
        await context.close();
    }
});
