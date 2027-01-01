import { expect, test } from '@playwright/test';

import {
    createMobileContext,
    createRunId,
    goOnlineFromWorkerDashboard,
    NAIROBI_ENJOYER_COORDS,
    NAIROBI_WORKER_COORDS,
    registerAccount,
    verifyWorkerAndCompleteProfile,
    waitForChannelAuth,
} from './helpers';

test('safety Block interrupts active En Route Link-Up live, stops location sharing, closes Conversation, and hides from Scan', async ({
    browser,
}) => {
    const runId = createRunId('block');
    const workerDisplayName = `Zuri ${runId}`;
    const enjoyerDisplayName = `Tariq ${runId}`;
    const workerEmail = `worker-${runId}@example.com`;
    const enjoyerEmail = `enjoyer-${runId}@example.com`;

    const workerContext = await createMobileContext(browser, NAIROBI_WORKER_COORDS);
    const enjoyerContext = await createMobileContext(browser, NAIROBI_ENJOYER_COORDS);

    try {
        const workerPage = await workerContext.newPage();
        const enjoyerPage = await enjoyerContext.newPage();

        // 1. Verified Online Sex Worker.
        await registerAccount(workerPage, {
            role: 'sex_worker',
            displayName: workerDisplayName,
            email: workerEmail,
        });
        await verifyWorkerAndCompleteProfile(workerPage, {
            bio: 'Verified Nairobi outcall profile.',
            serviceName: 'Short Time',
            rateKes: 4000,
        });
        await goOnlineFromWorkerDashboard(workerPage);

        const workerPokesAuth = waitForChannelAuth(workerPage, 'private-users.');
        await workerPage.goto('/worker/pokes');
        await workerPokesAuth;

        // 2. Sex Enjoyer discovers Sex Worker in Scan and sends Poke.
        await registerAccount(enjoyerPage, {
            role: 'sex_enjoyer',
            displayName: enjoyerDisplayName,
            email: enjoyerEmail,
        });

        const workerCard = enjoyerPage.locator('a', { hasText: workerDisplayName }).first();
        await expect(workerCard).toBeVisible();
        await workerCard.click();
        await expect(enjoyerPage).toHaveURL(/\/workers\/\d+/);
        await enjoyerPage.getByRole('button', { name: 'Send a Poke' }).click();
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
        await expect(enjoyerPage.getByRole('status')).toContainText(/User blocked/i);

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
        await enjoyerPage.getByRole('button', { name: 'Use My Location' }).click();
        await expect(enjoyerPage).toHaveURL(/\/scan\?.*lat=/);
        await expect(enjoyerPage.locator('a', { hasText: workerDisplayName })).toHaveCount(0);
    } finally {
        await workerContext.close();
        await enjoyerContext.close();
    }
});
