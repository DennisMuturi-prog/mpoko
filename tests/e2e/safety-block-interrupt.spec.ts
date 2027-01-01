import { expect, test } from '@playwright/test';

import {
    configureWorkerProfile,
    createMobileContext,
    getEnjoyerAccount,
    getNearbyEnjoyerCoords,
    getWorkerAccount,
    getWorkerCoords,
    goOnlineFromWorkerDashboard,
    loginAccount,
    waitForChannelAuth,
} from './helpers';

test('safety Block interrupts active En Route Link-Up live, stops location sharing, closes Conversation, and hides from Scan', async ({
    browser,
}) => {
    const worker = getWorkerAccount(3);
    const enjoyer = getEnjoyerAccount(3);
    const workerDisplayName = worker.display_name;
    const enjoyerDisplayName = enjoyer.display_name;

    const workerContext = await createMobileContext(browser, getWorkerCoords(worker));
    const enjoyerContext = await createMobileContext(browser, getNearbyEnjoyerCoords(worker));
    const workerPage = await workerContext.newPage();
    const enjoyerPage = await enjoyerContext.newPage();

    try {
        // 1. Verified Online Sex Worker.
        await loginAccount(workerPage, worker);
        await configureWorkerProfile(workerPage, {
            bio: 'Verified Nairobi outcall profile.',
            serviceName: 'Short Time',
            rateKes: 4000,
        });
        await goOnlineFromWorkerDashboard(workerPage);

        const workerPokesAuth = waitForChannelAuth(workerPage, 'private-users.');
        await workerPage.goto('/worker/pokes');
        await workerPokesAuth;

        // 2. Sex Enjoyer discovers Sex Worker in Map-First Scan and sends Poke.
        await loginAccount(enjoyerPage, enjoyer);

        await expect(enjoyerPage).toHaveURL(/\/scan\?.*lat=/);
        const fuzzyMap = enjoyerPage.locator('[aria-label="Fuzzy Scan overview map"]');
        await expect(fuzzyMap).toBeVisible();

        const workerMarker = fuzzyMap.getByRole('button', { name: new RegExp(workerDisplayName) });
        await expect(workerMarker).toBeVisible();
        await workerMarker.click();

        const previewCard = enjoyerPage.getByRole('region', { name: `${workerDisplayName} preview` });
        await expect(previewCard).toBeVisible();
        await previewCard.getByRole('link', { name: 'View Profile' }).click();
        await expect(enjoyerPage).toHaveURL(/\/workers\/\d+/);
        await enjoyerPage
            .getByRole('region', { name: 'Profile overview' })
            .getByRole('button', { name: /^Poke/ })
            .click();
        await enjoyerPage
            .getByRole('dialog', { name: `Poke ${workerDisplayName}` })
            .getByRole('button', { name: 'Send a Poke' })
            .click();
        await expect(enjoyerPage).toHaveURL(/\/pokes$/);
        await expect(enjoyerPage.locator('li', { hasText: workerDisplayName }).getByText('Pending')).toBeVisible();

        // 3. Sex Worker accepts Poke -> both join Conversation -> establish confirmed En Route Link-Up with live location.
        const incomingPoke = workerPage.locator('li', { hasText: enjoyerDisplayName }).first();
        await expect(incomingPoke).toBeVisible();

        const workerConvAuth = waitForChannelAuth(workerPage, 'private-conversations.');
        await incomingPoke.getByRole('button', { name: 'Accept Poke' }).click();
        await expect(workerPage).toHaveURL(/\/conversations\/\d+/);
        await workerConvAuth;
        const conversationUrl = workerPage.url();

        const enjoyerConvAuth = waitForChannelAuth(enjoyerPage, 'private-conversations.');
        await enjoyerPage.goto(conversationUrl);
        await enjoyerConvAuth;

        await enjoyerPage.getByRole('button', { name: 'Propose a Link-Up' }).click();
        await enjoyerPage
            .getByRole('group', { name: 'Select Services' })
            .getByRole('button', { name: /Short Time/ })
            .click();
        await expect(enjoyerPage.locator('#linkup-rate')).toHaveValue('4000');
        await enjoyerPage.getByRole('button', { name: 'Send Proposal' }).click();

        await workerPage.getByRole('button', { name: 'Confirm Link-Up' }).click();
        await expect(enjoyerPage.getByText('Link-Up confirmed!')).toBeVisible();

        const workerLocAuth = waitForChannelAuth(workerPage, 'private-link-ups.');
        await enjoyerPage.getByRole('button', { name: 'Share Live Location' }).click();
        await workerLocAuth;

        await workerPage.getByRole('button', { name: 'On My Way' }).click();
        await expect(enjoyerPage.getByText('Sex Worker is En Route.')).toBeVisible();

        const navMap = workerPage.locator('[aria-label="Link-Up navigation map"]');
        await expect(navMap).toBeVisible();
        await expect(navMap.locator('.mpoko-live-pin')).toBeVisible();

        // 4. Sex Enjoyer triggers Block from the active Conversation.
        await enjoyerPage.getByRole('button', { name: 'Block', exact: true }).first().click();
        const blockDialog = enjoyerPage.getByRole('dialog');
        await expect(blockDialog).toBeVisible();
        await blockDialog.getByRole('button', { name: 'Confirm Block' }).click();

        // Blocker is redirected away with confirmation flash, and revisiting the Conversation shows Blocked.
        await expect(enjoyerPage).toHaveURL(/\/scan/);
        await expect(enjoyerPage.getByRole('status').filter({ hasText: /User blocked/i })).toBeVisible();

        // 5. WITHOUT page reload on Context A (Sex Worker), navigation map/pin vanish and Conversation becomes Blocked!
        await expect(navMap).toHaveCount(0);
        await expect(workerPage.locator('.mpoko-live-pin')).toHaveCount(0);
        await expect(workerPage.getByText('Conversation closed — Blocked')).toBeVisible();
        await expect(workerPage.locator('#message-body')).toHaveCount(0);

        // Verify Context B also sees Blocked when opening the closed Conversation.
        await enjoyerPage.goto(conversationUrl);
        await expect(enjoyerPage.getByText('Conversation closed — Blocked')).toBeVisible();
        await expect(enjoyerPage.locator('#message-body')).toHaveCount(0);

        // 6. Sex Worker returns Online -> Sex Enjoyer runs Scan -> Sex Worker is completely hidden!
        await goOnlineFromWorkerDashboard(workerPage);

        await enjoyerPage.goto('/scan');
        await expect(enjoyerPage).toHaveURL(/\/scan\?.*lat=/);

        const refreshScanResponse = enjoyerPage.waitForResponse(
            (response) => response.url().includes('/scan?') && response.status() === 200,
        );
        await enjoyerPage.getByRole('button', { name: 'Refresh Scan' }).click();
        await refreshScanResponse;

        await expect(
            enjoyerPage
                .locator('[aria-label="Fuzzy Scan overview map"]')
                .getByRole('button', { name: new RegExp(workerDisplayName) }),
        ).toHaveCount(0);
        await expect(enjoyerPage.locator('a', { hasText: workerDisplayName })).toHaveCount(0);
        expect(await enjoyerPage.locator('body').innerText()).not.toContain(workerDisplayName);
    } finally {
        await workerContext.close();
        await enjoyerContext.close();
    }
});
