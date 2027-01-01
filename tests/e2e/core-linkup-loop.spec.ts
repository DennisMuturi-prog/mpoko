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

test('core Link-Up loop: Verification, Scan, multi-Service Poke, negotiated bundled Link-Up, live location, arrival, and mutual Ratings', async ({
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

        // 1. Sex Worker registers, completes Fake Verification, lists multiple Services + KES Rates + PNG cover, and goes Online.
        await registerAccount(workerPage, {
            role: 'sex_worker',
            displayName: workerDisplayName,
            email: workerEmail,
        });
        await verifyWorkerAndCompleteProfile(workerPage, {
            bio: 'Friendly outcall companionship around Nairobi.',
            services: [
                { name: 'Short Time', rateKes: 3500 },
                { name: 'Massage', rateKes: 2500 },
                { name: '1 Hour', rateKes: 5000 },
            ],
        });
        await goOnlineFromWorkerDashboard(workerPage);

        // Keep Sex Worker open on /worker/pokes BEFORE Sex Enjoyer sends a Poke to verify live Reverb delivery.
        const workerPokesAuth = waitForChannelAuth(workerPage, 'private-users.');
        await workerPage.goto('/worker/pokes');
        await workerPokesAuth;
        await expect(workerPage.getByRole('heading', { name: 'Incoming Pokes' })).toBeVisible();

        // 2. Sex Enjoyer registers, runs Scan with nearby GPS, checks fuzzy map + privacy, opens profile, and sends bundled Poke.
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

        // Open Sex Worker profile, check private Gallery image loaded and KES Rates displayed.
        await workerCard.click();
        await expect(enjoyerPage).toHaveURL(/\/workers\/\d+/);
        const workerProfileUrl = enjoyerPage.url();
        await expect(enjoyerPage.getByRole('heading', { name: new RegExp(workerDisplayName) })).toBeVisible();
        await expect(enjoyerPage.getByText('KES 3,500', { exact: true })).toBeVisible();
        await expect(enjoyerPage.getByText('KES 2,500', { exact: true })).toBeVisible();
        await expect(enjoyerPage.getByText('KES 5,000', { exact: true })).toBeVisible();
        await expect(enjoyerPage.locator('#poke-service')).toHaveCount(0);

        const galleryImg = enjoyerPage.locator(`img[alt^="${workerDisplayName} Gallery photo"]`).first();
        await expect(galleryImg).toBeVisible();
        await expect
            .poll(async () => galleryImg.evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth > 0))
            .toBe(true);

        // Select Short Time + Massage directly in Services & Listed KES Rates, verify live total, test Clear, then re-select.
        const profileServicePicker = enjoyerPage.getByRole('group', { name: 'Select Services' });
        const profileShortTimeBtn = profileServicePicker.getByRole('button', { name: /Short Time/ });
        const profileMassageBtn = profileServicePicker.getByRole('button', { name: /Massage/ });
        await profileShortTimeBtn.click();
        await expect(profileShortTimeBtn).toHaveAttribute('aria-pressed', 'true');
        await profileMassageBtn.click();
        await expect(profileMassageBtn).toHaveAttribute('aria-pressed', 'true');
        await expect(enjoyerPage.getByText('2 Services selected')).toBeVisible();
        await expect(enjoyerPage.getByText('KES 6,000', { exact: true }).first()).toBeVisible();

        await enjoyerPage.getByRole('button', { name: 'Clear', exact: true }).click();
        await expect(profileShortTimeBtn).toHaveAttribute('aria-pressed', 'false');
        await expect(profileMassageBtn).toHaveAttribute('aria-pressed', 'false');
        await expect(enjoyerPage.getByText('No Services selected', { exact: true })).toBeVisible();
        await expect(enjoyerPage.getByText('KES 0', { exact: true })).toBeVisible();
        await expect(enjoyerPage.getByText(/General Poke/)).toBeVisible();

        await profileShortTimeBtn.click();
        await expect(profileShortTimeBtn).toHaveAttribute('aria-pressed', 'true');
        await profileMassageBtn.click();
        await expect(profileMassageBtn).toHaveAttribute('aria-pressed', 'true');
        await expect(enjoyerPage.getByText('2 Services selected')).toBeVisible();
        await expect(enjoyerPage.getByText('KES 6,000', { exact: true }).first()).toBeVisible();

        // Send bundled Poke with note (redirects to /pokes with live Pending status).
        await enjoyerPage.fill('#poke-note', 'Hi, free around Kilimani this evening?');
        const enjoyerPokesAuth = waitForChannelAuth(enjoyerPage, 'private-users.');
        await enjoyerPage.getByRole('button', { name: 'Send a Poke' }).click();
        await expect(enjoyerPage).toHaveURL(/\/pokes$/);
        await enjoyerPokesAuth;
        const sentPokeItem = enjoyerPage.locator('li', { hasText: workerDisplayName }).first();
        await expect(sentPokeItem.getByText('Pending')).toBeVisible();
        await expect(sentPokeItem).toContainText('Short Time');
        await expect(sentPokeItem).toContainText('Massage');
        await expect(sentPokeItem).toContainText('KES 6,000');

        // 3. Sex Worker receives bundled Poke LIVE via Reverb WebSocket WITHOUT reloading, then accepts.
        const incomingPokeItem = workerPage.locator('li', { hasText: enjoyerDisplayName }).first();
        await expect(incomingPokeItem).toBeVisible();
        await expect(incomingPokeItem).toContainText('Short Time');
        await expect(incomingPokeItem).toContainText('Massage');
        await expect(incomingPokeItem).toContainText('KES 6,000');
        await expect(incomingPokeItem).toContainText('Hi, free around Kilimani this evening?');

        const workerConvAuth = waitForChannelAuth(workerPage, 'private-conversations.');
        await incomingPokeItem.getByRole('button', { name: 'Accept Poke' }).click();
        await expect(workerPage).toHaveURL(/\/conversations\/\d+/);
        await workerConvAuth;

        // 4. Sex Enjoyer sees the Poke accepted LIVE on /pokes, opens the Conversation, checks Poke context, and chats LIVE.
        const openConversationLink = sentPokeItem.getByRole('link', { name: 'Open Conversation' });
        await expect(openConversationLink).toBeVisible();
        const enjoyerConvAuth = waitForChannelAuth(enjoyerPage, 'private-conversations.');
        await openConversationLink.click();
        await expect(enjoyerPage).toHaveURL(/\/conversations\/\d+/);
        await enjoyerConvAuth;
        await expect(enjoyerPage.getByRole('heading', { name: workerDisplayName })).toBeVisible();

        const enjoyerPokeBanner = enjoyerPage.locator('div', { hasText: 'Opened from Poke' }).first();
        await expect(enjoyerPokeBanner).toContainText('Short Time');
        await expect(enjoyerPokeBanner).toContainText('Massage');
        await expect(enjoyerPokeBanner).toContainText('KES 6,000');

        await enjoyerPage.fill('#message-body', 'Hey, could we bundle Short Time + Massage for KES 5,500?');
        await enjoyerPage.getByRole('button', { name: 'Send Message' }).click();
        await expect(workerPage.getByText('Hey, could we bundle Short Time + Massage for KES 5,500?')).toBeVisible();

        await workerPage.fill('#message-body', 'Yes, KES 5,500 works — send the Link-Up proposal.');
        await workerPage.getByRole('button', { name: 'Send Message' }).click();
        await expect(enjoyerPage.getByText('Yes, KES 5,500 works — send the Link-Up proposal.')).toBeVisible();

        // 5. Sex Enjoyer opens multi-Service Link-Up proposal form, negotiates custom lump-sum KES 5,500, and submits.
        const enjoyerLinkUpSection = enjoyerPage.locator('section[aria-label="Link-Up"]');
        await enjoyerLinkUpSection.getByRole('button', { name: 'Propose a Link-Up' }).click();
        await expect(enjoyerPage.locator('#linkup-service')).toHaveCount(0);

        const servicePicker = enjoyerLinkUpSection.getByRole('group', { name: 'Select Services' });
        const linkUpShortTimeBtn = servicePicker.getByRole('button', { name: /Short Time/ });
        const linkUpMassageBtn = servicePicker.getByRole('button', { name: /Massage/ });
        const linkUpOneHourBtn = servicePicker.getByRole('button', { name: /1 Hour/ });

        await expect(linkUpShortTimeBtn).toHaveAttribute('aria-pressed', 'true');
        await expect(linkUpMassageBtn).toHaveAttribute('aria-pressed', 'true');
        await expect(linkUpOneHourBtn).toHaveAttribute('aria-pressed', 'false');
        await expect(enjoyerLinkUpSection).toContainText('KES 6,000');
        await expect(enjoyerPage.locator('#linkup-rate')).toHaveValue('6000');

        // Enter custom negotiated lump-sum rate, verify Reset to listed total snaps back to 6000, then re-enter 5500.
        await enjoyerPage.fill('#linkup-rate', '5500');
        const resetRateBtn = enjoyerLinkUpSection.getByRole('button', { name: 'Reset to listed total' });
        await expect(resetRateBtn).toBeVisible();
        await resetRateBtn.click();
        await expect(enjoyerPage.locator('#linkup-rate')).toHaveValue('6000');
        await expect(resetRateBtn).toHaveCount(0);

        // Re-enter custom negotiated lump-sum rate; toggling another Service recalculates Listed total WITHOUT wiping 5500.
        await enjoyerPage.fill('#linkup-rate', '5500');
        await linkUpOneHourBtn.click();
        await expect(linkUpOneHourBtn).toHaveAttribute('aria-pressed', 'true');
        await expect(enjoyerLinkUpSection).toContainText('KES 11,000');
        await expect(enjoyerPage.locator('#linkup-rate')).toHaveValue('5500');

        await linkUpOneHourBtn.click();
        await expect(linkUpOneHourBtn).toHaveAttribute('aria-pressed', 'false');
        await expect(enjoyerLinkUpSection).toContainText('KES 6,000');
        await expect(enjoyerPage.locator('#linkup-rate')).toHaveValue('5500');

        await enjoyerPage.fill('#linkup-note', 'Gate B, ring apartment 4B');
        await enjoyerLinkUpSection.getByRole('button', { name: 'Send Proposal' }).click();

        // Sex Worker receives live LinkUpUpdated with full Service Bundle, Listed total KES 6,000, and Agreed Rate KES 5,500.
        const workerLinkUpSection = workerPage.locator('section[aria-label="Link-Up"]');
        await expect(workerLinkUpSection).toContainText('Gate B, ring apartment 4B');
        await expect(workerLinkUpSection).toContainText('Short Time');
        await expect(workerLinkUpSection).toContainText('Massage');
        await expect(workerLinkUpSection).toContainText('KES 6,000');
        await expect(workerLinkUpSection).toContainText('KES 5,500');
        await workerLinkUpSection.getByRole('button', { name: 'Confirm Link-Up' }).click();

        await expect(workerLinkUpSection.getByText(/Link-Up confirmed!/)).toBeVisible();
        await expect(enjoyerLinkUpSection.getByText(/Link-Up confirmed!/)).toBeVisible();

        // Verify the Worker Profile Service Bundle calculator still works while the Sex Worker is Busy (Poke form unavailable).
        const busyProfilePage = await enjoyerContext.newPage();
        try {
            await busyProfilePage.goto(workerProfileUrl);
            await expect(busyProfilePage.getByText('Busy', { exact: true })).toBeVisible();
            await expect(busyProfilePage.getByRole('button', { name: 'Send a Poke' })).toHaveCount(0);
            const busyPicker = busyProfilePage.getByRole('group', { name: 'Select Services' });
            await busyPicker.getByRole('button', { name: /Short Time/ }).click();
            await busyPicker.getByRole('button', { name: /1 Hour/ }).click();
            await expect(busyProfilePage.getByText('2 Services selected')).toBeVisible();
            await expect(busyProfilePage.getByText('KES 8,500', { exact: true })).toBeVisible();
        } finally {
            await busyProfilePage.close();
        }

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

        // 8. Mark Completed -> Rating prompts render the bundled Services & KES 5,500 -> BOTH submit mutual Ratings.
        await workerPage.getByRole('button', { name: 'Mark Completed' }).click();
        await expect(workerPage.getByText('Link-Up Completed')).toBeVisible();
        await expect(enjoyerPage.getByText('Link-Up Completed')).toBeVisible();

        const workerRatingForm = workerPage.locator('form', { has: workerPage.locator('#rating-comment') });
        await expect(workerRatingForm).toContainText('Short Time');
        await expect(workerRatingForm).toContainText('Massage');
        await expect(workerRatingForm).toContainText('KES 6,000');
        await expect(workerRatingForm).toContainText('KES 5,500');

        await workerRatingForm.getByRole('button', { name: 'Rate 5 out of 5' }).click();
        await workerRatingForm.locator('#rating-comment').fill('Respectful and clear communication.');
        await workerRatingForm.getByRole('button', { name: 'Submit Rating' }).click();
        await expect(workerPage.getByText('Rating submitted (5/5)')).toBeVisible();

        const enjoyerRatingForm = enjoyerPage.locator('form', { has: enjoyerPage.locator('#rating-comment') });
        await expect(enjoyerRatingForm).toContainText('Short Time');
        await expect(enjoyerRatingForm).toContainText('Massage');
        await expect(enjoyerRatingForm).toContainText('KES 6,000');
        await expect(enjoyerRatingForm).toContainText('KES 5,500');

        await enjoyerRatingForm.getByRole('button', { name: 'Rate 5 out of 5' }).click();
        await enjoyerRatingForm.locator('#rating-comment').fill('Punctual and great Link-Up experience.');
        await enjoyerRatingForm.getByRole('button', { name: 'Submit Rating' }).click();
        await expect(enjoyerPage.getByText('Rating submitted (5/5)')).toBeVisible();
    } finally {
        await workerContext.close();
        await enjoyerContext.close();
    }
});
