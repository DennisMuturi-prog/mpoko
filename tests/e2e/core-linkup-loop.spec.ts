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

test('core Link-Up loop: Verification, Scan, live Poke, live Conversation, live location, arrival, and mutual Ratings', async ({
    browser,
}) => {
    const runId = createRunId('core');
    const workerDisplayName = `Nia ${runId}`;
    const enjoyerDisplayName = `Kobe ${runId}`;
    const workerEmail = `worker-${runId}@example.com`;
    const enjoyerEmail = `enjoyer-${runId}@example.com`;

    const workerContext = await createMobileContext(browser, NAIROBI_WORKER_COORDS);
    const enjoyerContext = await createMobileContext(browser, NAIROBI_ENJOYER_COORDS);

    try {
        const workerPage = await workerContext.newPage();
        const enjoyerPage = await enjoyerContext.newPage();

        // 1. Sex Worker registers, completes Fake Verification, sets profile + Service Rate + PNG cover, and goes Online.
        await registerAccount(workerPage, {
            role: 'sex_worker',
            displayName: workerDisplayName,
            email: workerEmail,
        });
        await verifyWorkerAndCompleteProfile(workerPage, {
            bio: 'Friendly outcall companionship around Nairobi.',
            serviceName: 'Short Time',
            rateKes: 3500,
        });
        await goOnlineFromWorkerDashboard(workerPage);

        // Keep Sex Worker open on /worker/pokes BEFORE Sex Enjoyer sends a Poke to verify live Reverb delivery.
        const workerPokesAuth = waitForChannelAuth(workerPage, 'private-users.');
        await workerPage.goto('/worker/pokes');
        await workerPokesAuth;
        await expect(workerPage.getByRole('heading', { name: 'Incoming Pokes' })).toBeVisible();

        // 2. Sex Enjoyer registers, runs Scan with nearby GPS, checks fuzzy map + privacy, opens profile, and sends Poke.
        await registerAccount(enjoyerPage, {
            role: 'sex_enjoyer',
            displayName: enjoyerDisplayName,
            email: enjoyerEmail,
        });

        // Wait for initial auto-Scan (or trigger explicitly) to render results with approximate distance.
        await expect(enjoyerPage.getByRole('heading', { name: 'Scan Nearby Sex Workers' })).toBeVisible();
        const workerCard = enjoyerPage.locator('a', { hasText: workerDisplayName }).first();
        await expect(workerCard).toBeVisible();
        await expect(workerCard).toContainText(/km away/i);

        // Verify exact Sex Worker GPS coordinates are NEVER leaked into the Scan DOM.
        const scanDomText = await enjoyerPage.locator('body').innerText();
        expect(scanDomText).not.toContain('-1.2921');
        expect(scanDomText).not.toContain('36.8219');

        // Verify Leaflet fuzzy zone overview map renders interactive zone circle(s).
        const fuzzyMap = enjoyerPage.locator('[aria-label="Fuzzy Scan overview map"]');
        await expect(fuzzyMap).toBeVisible();
        await expect(fuzzyMap.locator('.leaflet-interactive').first()).toBeVisible();

        // Open Sex Worker profile, check private Gallery image loaded and KES Rate displayed.
        await workerCard.click();
        await expect(enjoyerPage).toHaveURL(/\/workers\/\d+/);
        await expect(enjoyerPage.getByRole('heading', { name: new RegExp(workerDisplayName) })).toBeVisible();
        await expect(enjoyerPage.getByText('KES 3,500', { exact: true })).toBeVisible();

        const galleryImg = enjoyerPage.locator(`img[alt^="${workerDisplayName} Gallery photo"]`).first();
        await expect(galleryImg).toBeVisible();
        await expect
            .poll(async () => galleryImg.evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth > 0))
            .toBe(true);

        // Send Poke with Service & note (redirects to /pokes with live Pending status).
        await enjoyerPage.locator('#poke-service').selectOption({ label: 'Short Time (KES 3,500)' });
        await enjoyerPage.fill('#poke-note', 'Hi, free around Kilimani this evening?');
        const enjoyerPokesAuth = waitForChannelAuth(enjoyerPage, 'private-users.');
        await enjoyerPage.getByRole('button', { name: 'Send a Poke' }).click();
        await expect(enjoyerPage).toHaveURL(/\/pokes$/);
        await enjoyerPokesAuth;
        const sentPokeItem = enjoyerPage.locator('li', { hasText: workerDisplayName }).first();
        await expect(sentPokeItem.getByText('Pending')).toBeVisible();

        // 3. Sex Worker receives Poke LIVE via Reverb WebSocket WITHOUT reloading, then accepts.
        const incomingPokeItem = workerPage.locator('li', { hasText: enjoyerDisplayName }).first();
        await expect(incomingPokeItem).toBeVisible();
        await expect(incomingPokeItem).toContainText('Hi, free around Kilimani this evening?');

        const workerConvAuth = waitForChannelAuth(workerPage, 'private-conversations.');
        await incomingPokeItem.getByRole('button', { name: 'Accept Poke' }).click();
        await expect(workerPage).toHaveURL(/\/conversations\/\d+/);
        await workerConvAuth;

        // 4. Sex Enjoyer sees the Poke accepted LIVE on /pokes, opens the Conversation, and exchanges live messages WITHOUT reload.
        const openConversationLink = sentPokeItem.getByRole('link', { name: 'Open Conversation' });
        await expect(openConversationLink).toBeVisible();
        const enjoyerConvAuth = waitForChannelAuth(enjoyerPage, 'private-conversations.');
        await openConversationLink.click();
        await expect(enjoyerPage).toHaveURL(/\/conversations\/\d+/);
        await enjoyerConvAuth;
        await expect(enjoyerPage.getByRole('heading', { name: workerDisplayName })).toBeVisible();

        await enjoyerPage.fill('#message-body', 'Hey, are you ready for Short Time at KES 3,500?');
        await enjoyerPage.getByRole('button', { name: 'Send Message' }).click();
        await expect(workerPage.getByText('Hey, are you ready for Short Time at KES 3,500?')).toBeVisible();

        await workerPage.fill('#message-body', 'Yes, ready whenever you confirm the Link-Up.');
        await workerPage.getByRole('button', { name: 'Send Message' }).click();
        await expect(enjoyerPage.getByText('Yes, ready whenever you confirm the Link-Up.')).toBeVisible();

        // 5. Sex Enjoyer proposes a Link-Up -> Sex Worker sees it LIVE and confirms.
        await enjoyerPage.getByRole('button', { name: 'Propose a Link-Up' }).click();
        await enjoyerPage.fill('#linkup-rate', '3500');
        await enjoyerPage.fill('#linkup-note', 'Gate B, ring apartment 4B');
        await enjoyerPage.getByRole('button', { name: 'Send Proposal' }).click();

        await expect(workerPage.getByText('Gate B, ring apartment 4B')).toBeVisible();
        await workerPage.getByRole('button', { name: 'Confirm Link-Up' }).click();

        await expect(workerPage.getByText('Link-Up confirmed!')).toBeVisible();
        await expect(enjoyerPage.getByText('Link-Up confirmed!')).toBeVisible();

        // 6. Sex Enjoyer clicks Share Live Location -> Sex Worker sees Leaflet navigation map, live pin, and Google Maps link LIVE.
        const workerLocationChannelAuth = waitForChannelAuth(workerPage, 'private-link-ups.');
        await enjoyerPage.getByRole('button', { name: 'Share Live Location' }).click();
        await expect(enjoyerPage.getByText(/Streaming Live|Sharing Active/)).toBeVisible();
        await workerLocationChannelAuth;

        const navMap = workerPage.locator('[aria-label="Link-Up navigation map"]');
        await expect(navMap).toBeVisible();
        await expect(navMap.locator('.mpoko-live-pin')).toBeVisible();
        const mapsLink = workerPage.getByRole('link', { name: 'Open in Google Maps' });
        await expect(mapsLink).toBeVisible();
        await expect(mapsLink).toHaveAttribute('href', /https:\/\/www\.google\.com\/maps\/dir\/\?api=1&destination=/);

        // 7. Sex Worker marks En Route -> marks Arrived -> live map/pin disappears immediately and sharing stops!
        await workerPage.getByRole('button', { name: 'On My Way' }).click();
        await expect(workerPage.getByText('Sex Worker is En Route.')).toBeVisible();
        await expect(enjoyerPage.getByText('Sex Worker is En Route.')).toBeVisible();

        await workerPage.getByRole('button', { name: 'Mark Arrived' }).click();
        await expect(navMap).toHaveCount(0);
        await expect(workerPage.locator('.mpoko-live-pin')).toHaveCount(0);
        await expect(enjoyerPage.getByText(/Streaming Live|Sharing Active/)).toHaveCount(0);
        await expect(workerPage.getByText('Arrival recorded.')).toBeVisible();

        // 8. Mark Completed -> BOTH Sex Worker and Sex Enjoyer submit mutual Ratings and see confirmation.
        await workerPage.getByRole('button', { name: 'Mark Completed' }).click();
        await expect(workerPage.getByText('Link-Up Completed')).toBeVisible();
        await expect(enjoyerPage.getByText('Link-Up Completed')).toBeVisible();

        await workerPage.getByRole('button', { name: 'Rate 5 out of 5' }).click();
        await workerPage.fill('#rating-comment', 'Respectful and clear communication.');
        await workerPage.getByRole('button', { name: 'Submit Rating' }).click();
        await expect(workerPage.getByText('Rating submitted (5/5)')).toBeVisible();

        await enjoyerPage.getByRole('button', { name: 'Rate 5 out of 5' }).click();
        await enjoyerPage.fill('#rating-comment', 'Punctual and great Link-Up experience.');
        await enjoyerPage.getByRole('button', { name: 'Submit Rating' }).click();
        await expect(enjoyerPage.getByText('Rating submitted (5/5)')).toBeVisible();
    } finally {
        await workerContext.close();
        await enjoyerContext.close();
    }
});
