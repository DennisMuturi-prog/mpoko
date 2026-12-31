import { expect, test } from '@playwright/test';

import {
    createDeniedGeolocationContext,
    createRunId,
    registerAccount,
    verifyWorkerAndCompleteProfile,
} from './helpers';

test('geolocation denied shows clear recovery UX for Sex Worker going Online and Sex Enjoyer running Scan', async ({
    browser,
}) => {
    const runId = createRunId('geodeny');

    // 1. Verified, profile-complete Sex Worker attempts to Go Online with geolocation denied.
    const workerContext = await createDeniedGeolocationContext(browser);
    try {
        const workerPage = await workerContext.newPage();

        await registerAccount(workerPage, {
            role: 'sex_worker',
            displayName: `Amina ${runId}`,
            email: `worker-${runId}@example.com`,
        });
        await verifyWorkerAndCompleteProfile(workerPage, {
            bio: 'Ready to go Online once location access is granted.',
            serviceName: 'Short Time',
            rateKes: 3000,
        });

        await workerPage.goto('/worker');
        await workerPage.getByRole('button', { name: 'Go Online' }).click();

        const workerAlert = workerPage.getByRole('alert');
        await expect(workerAlert).toBeVisible();
        await expect(workerAlert).toContainText('Location Permission Denied');
        await expect(workerAlert).toContainText(/Location access was denied/i);

        const retryWorkerBtn = workerAlert.getByRole('button', { name: 'Retry Location & Go Online' });
        await expect(retryWorkerBtn).toBeVisible();
        await expect(workerPage.getByText('Offline', { exact: true })).toBeVisible();

        // Triggering Retry re-invokes geolocation and keeps clear recovery UX without switching Online.
        await retryWorkerBtn.click();
        await expect(workerAlert).toContainText('Location Permission Denied');
        await expect(workerPage.getByText('Offline', { exact: true })).toBeVisible();
    } finally {
        await workerContext.close();
    }

    // 2. Sex Enjoyer attempts to run a Scan with geolocation denied.
    const enjoyerContext = await createDeniedGeolocationContext(browser);
    try {
        const enjoyerPage = await enjoyerContext.newPage();

        await registerAccount(enjoyerPage, {
            role: 'sex_enjoyer',
            displayName: `Dante ${runId}`,
            email: `enjoyer-${runId}@example.com`,
        });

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
