import { expect, type Locator, test } from '@playwright/test';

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

async function expectVisibleWithoutScrolling(locator: Locator, label: string): Promise<void> {
    await expect(locator, `${label} should be visible`).toBeVisible();
    const metrics = await locator.evaluate((el) => {
        const rect = el.getBoundingClientRect();
        let clipTop = 0;
        let clipBottom = window.innerHeight;
        let parent = el.parentElement;
        while (parent) {
            const style = window.getComputedStyle(parent);
            if (style.overflowY === 'auto' || style.overflowY === 'scroll' || style.overflowY === 'hidden') {
                const parentRect = parent.getBoundingClientRect();
                clipTop = Math.max(clipTop, parentRect.top);
                clipBottom = Math.min(clipBottom, parentRect.bottom);
            }
            parent = parent.parentElement;
        }
        return {
            top: rect.top,
            bottom: rect.bottom,
            clipTop,
            clipBottom,
        };
    });
    expect(
        metrics.top,
        `${label} top (${metrics.top}) should be within visible bounds (>= ${metrics.clipTop}) without scrolling`,
    ).toBeGreaterThanOrEqual(metrics.clipTop - 1);
    expect(
        metrics.bottom,
        `${label} bottom (${metrics.bottom}) should be within visible bounds (<= ${metrics.clipBottom}) without scrolling`,
    ).toBeLessThanOrEqual(metrics.clipBottom + 1);
}

test('core Link-Up loop: Scan, multi-Service Poke, negotiated bundled Link-Up, live location, arrival, and mutual Ratings', async ({
    browser,
}) => {
    const worker = getWorkerAccount(1);
    const enjoyer = getEnjoyerAccount(1);
    const workerDisplayName = worker.display_name;
    const enjoyerDisplayName = enjoyer.display_name;
    const workerCoords = getWorkerCoords(worker);
    const enjoyerCoords = getNearbyEnjoyerCoords(worker);

    const workerContext = await createMobileContext(browser, workerCoords);
    const enjoyerContext = await createMobileContext(browser, enjoyerCoords);
    const workerPage = await workerContext.newPage();
    const enjoyerPage = await enjoyerContext.newPage();

    try {
        // 1. Pre-verified Sex Worker signs in, configures bio + multiple Services & KES Rates, and goes Online.
        await loginAccount(workerPage, worker);
        await configureWorkerProfile(workerPage, {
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

        // 2. Sex Enjoyer signs in, runs Scan with nearby GPS, checks map-first UI + privacy, opens profile, and sends bundled Poke.
        await loginAccount(enjoyerPage, enjoyer);

        // Wait for initial auto-Scan to enter the Map-First view with approximate zones.
        await expect(enjoyerPage).toHaveURL(/\/scan\?.*lat=/);
        const fuzzyMap = enjoyerPage.locator('[aria-label="Fuzzy Scan overview map"]');
        await expect(fuzzyMap).toBeVisible();
        await expect(fuzzyMap.locator('.leaflet-interactive').first()).toBeVisible();
        await expect(enjoyerPage.getByText(/Approximate locations/i)).toBeVisible();

        // Tap the Sex Worker avatar marker on the map to reveal the docked preview card with approximate distance.
        const workerMarker = fuzzyMap.getByRole('button', { name: new RegExp(workerDisplayName) });
        await expect(workerMarker).toBeVisible();
        await workerMarker.click();

        const previewCard = enjoyerPage.getByRole('region', { name: `${workerDisplayName} preview` });
        await expect(previewCard).toBeVisible();
        await expect(previewCard).toContainText(/km away/i);

        // Verify exact Sex Worker GPS coordinates are NEVER leaked into the Scan DOM.
        const scanDomText = await enjoyerPage.locator('body').innerText();
        expect(scanDomText).not.toContain(String(workerCoords.latitude));
        expect(scanDomText).not.toContain(String(workerCoords.longitude));

        // Open Sex Worker profile from the docked preview card, check above-the-fold priority (Poke, rating, gallery strip, Services & KES Rates).
        await previewCard.getByRole('link', { name: 'View Profile' }).click();
        await expect(enjoyerPage).toHaveURL(/\/workers\/\d+/);
        const workerProfileUrl = enjoyerPage.url();
        await expect(enjoyerPage.getByRole('heading', { name: new RegExp(workerDisplayName) })).toBeVisible();
        await expect(enjoyerPage.getByText('KES 3,500', { exact: true })).toBeVisible();
        await expect(enjoyerPage.getByText('KES 2,500', { exact: true })).toBeVisible();
        await expect(enjoyerPage.getByText('KES 5,000', { exact: true })).toBeVisible();
        await expect(enjoyerPage.locator('#poke-service')).toHaveCount(0);

        const profileOverview = enjoyerPage.getByRole('region', { name: 'Profile overview' });
        const topPokeBtn = profileOverview.getByRole('button', { name: /^Poke/ });
        await expect(topPokeBtn).toBeVisible();
        const servicesSection = enjoyerPage.getByRole('region', { name: 'Services and Listed KES Rates' });
        await expect(servicesSection).toBeVisible();

        // Bottom primary nav is hidden on profile detail view to reclaim vertical space, and sticky Poke bar stays hidden until Services are selected.
        await expect(enjoyerPage.locator('nav[aria-label="Primary navigation"]')).toHaveCount(0);
        const stickyBundleBar = enjoyerPage.getByRole('region', { name: 'Selected Service Bundle' });
        await expect(stickyBundleBar).toHaveCount(0);

        // Confirm Poke CTA and Services section are immediately visible above the fold on mobile (390x844).
        const topPokeBox = await topPokeBtn.boundingBox();
        const servicesBox = await servicesSection.boundingBox();
        expect(topPokeBox).not.toBeNull();
        expect(servicesBox).not.toBeNull();
        expect(topPokeBox!.y + topPokeBox!.height).toBeLessThan(844);
        expect(servicesBox!.y).toBeLessThan(500);

        const galleryImg = enjoyerPage.locator(`img[alt^="${workerDisplayName} Gallery photo"]`).first();
        await expect(galleryImg).toBeVisible();
        await expect
            .poll(async () => galleryImg.evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth > 0))
            .toBe(true);

        // Tap the Gallery strip photo to expand the full-screen Gallery viewer, then close it.
        await enjoyerPage.getByRole('button', { name: 'View Gallery photo 1' }).click();
        const galleryViewer = enjoyerPage.getByRole('dialog', { name: `${workerDisplayName} Gallery viewer` });
        await expect(galleryViewer).toBeVisible();
        await galleryViewer.getByRole('button', { name: 'Close Gallery' }).click();
        await expect(galleryViewer).toHaveCount(0);

        // Select Short Time + Massage directly in Services & Listed KES Rates -> progressive sticky Poke bar appears with total + Clear.
        const profileServicePicker = enjoyerPage.getByRole('group', { name: 'Select Services' });
        const profileShortTimeBtn = profileServicePicker.getByRole('button', { name: /Short Time/ });
        const profileMassageBtn = profileServicePicker.getByRole('button', { name: /Massage/ });
        await profileShortTimeBtn.click();
        await expect(profileShortTimeBtn).toHaveAttribute('aria-pressed', 'true');
        await profileMassageBtn.click();
        await expect(profileMassageBtn).toHaveAttribute('aria-pressed', 'true');
        await expect(enjoyerPage.getByText('2 Services selected')).toBeVisible();
        await expect(stickyBundleBar).toBeVisible();
        await expect(stickyBundleBar).toContainText('2 Services');
        await expect(stickyBundleBar).toContainText('KES 6,000');

        await stickyBundleBar.getByRole('button', { name: 'Clear', exact: true }).click();
        await expect(profileShortTimeBtn).toHaveAttribute('aria-pressed', 'false');
        await expect(profileMassageBtn).toHaveAttribute('aria-pressed', 'false');
        await expect(stickyBundleBar).toHaveCount(0);
        await expect(enjoyerPage.getByText('No Services selected', { exact: true })).toBeVisible();
        await expect(enjoyerPage.getByText('KES 0', { exact: true })).toBeVisible();

        // Opening Poke dialog from top Poke button with no Services selected shows General Poke option.
        await topPokeBtn.click();
        const pokeDialog = enjoyerPage.getByRole('dialog', { name: `Poke ${workerDisplayName}` });
        await expect(pokeDialog).toBeVisible();
        await expect(pokeDialog.getByText('General Poke — no Services selected')).toBeVisible();
        await pokeDialog.getByRole('button', { name: 'Cancel' }).click();
        await expect(pokeDialog).toHaveCount(0);

        // Select Short Time on profile -> open Poke dialog from sticky bar -> add Massage directly inside the Poke dialog.
        await profileShortTimeBtn.click();
        await expect(profileShortTimeBtn).toHaveAttribute('aria-pressed', 'true');
        await expect(enjoyerPage.getByText('1 Service selected')).toBeVisible();
        await expect(stickyBundleBar).toBeVisible();

        await stickyBundleBar.getByRole('button', { name: /^Poke/ }).click();
        await expect(pokeDialog).toBeVisible();
        const modalServicePicker = pokeDialog.getByRole('group', { name: 'Select Services for Poke' });
        await expect(modalServicePicker.getByRole('button', { name: /Short Time/ })).toHaveAttribute(
            'aria-pressed',
            'true',
        );
        await modalServicePicker.getByRole('button', { name: /Massage/ }).click();
        await expect(modalServicePicker.getByRole('button', { name: /Massage/ })).toHaveAttribute(
            'aria-pressed',
            'true',
        );
        await expect(pokeDialog).toContainText('Short Time + Massage');
        await expect(pokeDialog).toContainText('KES 6,000');

        await pokeDialog.locator('#poke-note').fill('Hi, free around Kilimani this evening?');
        const enjoyerPokesAuth = waitForChannelAuth(enjoyerPage, 'private-users.');
        await pokeDialog.getByRole('button', { name: 'Send a Poke' }).click();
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

        // 4. Sex Enjoyer sees the Poke accepted LIVE on /pokes, opens the Conversation on the first click (even if window focus reloads pokes mid-click), checks Poke context, and chats LIVE.
        await expect(
            enjoyerPage.getByText(`${workerDisplayName} accepted your Poke! Open the Conversation to start chatting.`),
        ).toBeVisible();
        const openConversationLink = sentPokeItem.getByRole('link', { name: 'Open Conversation' });
        await expect(openConversationLink).toBeVisible();
        const enjoyerConvAuth = waitForChannelAuth(enjoyerPage, 'private-conversations.');
        const openConvBox = await openConversationLink.boundingBox();
        expect(openConvBox).not.toBeNull();
        await enjoyerPage.mouse.move(openConvBox!.x + openConvBox!.width / 2, openConvBox!.y + openConvBox!.height / 2);
        await enjoyerPage.mouse.down();
        await enjoyerPage.evaluate(() => {
            window.dispatchEvent(new Event('focus'));
        });
        await enjoyerPage.waitForTimeout(100);
        await enjoyerPage.mouse.up();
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
        await expectVisibleWithoutScrolling(
            workerLinkUpSection.getByRole('button', { name: 'Confirm Link-Up' }),
            'Worker Confirm Link-Up button',
        );
        await expectVisibleWithoutScrolling(
            workerLinkUpSection.getByRole('button', { name: 'Decline' }),
            'Worker Decline button',
        );
        await expectVisibleWithoutScrolling(
            enjoyerLinkUpSection.getByRole('button', { name: 'Withdraw' }),
            'Enjoyer Withdraw button',
        );
        await workerLinkUpSection.getByRole('button', { name: 'Confirm Link-Up' }).click();

        await expect(
            workerLinkUpSection.getByText('Link-Up confirmed! You are now marked Busy and hidden from Scans.'),
        ).toBeVisible();
        await expect(workerLinkUpSection.getByText('The Sex Worker is now marked Busy')).toHaveCount(0);
        await expect(
            enjoyerLinkUpSection.getByText(
                `Link-Up confirmed! ${workerDisplayName} is now marked Busy and hidden from Scans.`,
            ),
        ).toBeVisible();

        // Before Sex Enjoyer shares location, Sex Worker must NOT have On My Way available, and Enjoyer's location controls must be visible without scrolling.
        await expect(workerLinkUpSection.getByRole('button', { name: 'On My Way' })).toHaveCount(0);
        await expectVisibleWithoutScrolling(
            workerLinkUpSection.getByRole('button', { name: 'Cancel Link-Up' }),
            'Worker Cancel Link-Up button before location',
        );
        await expectVisibleWithoutScrolling(
            enjoyerLinkUpSection.getByRole('button', { name: 'Share Live Location' }),
            'Enjoyer Share Live Location button',
        );
        await expectVisibleWithoutScrolling(
            enjoyerLinkUpSection.getByRole('button', { name: 'Drop Static Meeting-Point Pin' }),
            'Enjoyer Drop Static Pin button',
        );
        await expectVisibleWithoutScrolling(
            enjoyerLinkUpSection.getByRole('button', { name: 'Set Pin Manually' }),
            'Enjoyer Set Pin Manually button',
        );
        await expectVisibleWithoutScrolling(
            enjoyerLinkUpSection.getByRole('button', { name: 'Cancel Link-Up' }),
            'Enjoyer Cancel Link-Up button',
        );

        // Keep a second Sex Worker tab open on /worker while Busy to verify live Busy -> Offline update on completion.
        const workerDashboardPage = await workerContext.newPage();
        const workerDashboardAuth = waitForChannelAuth(workerDashboardPage, 'private-users.');
        await workerDashboardPage.goto('/worker');
        await workerDashboardAuth;
        await expect(workerDashboardPage.getByText('Currently Busy in an active Link-Up')).toBeVisible();
        await expect(workerDashboardPage.getByRole('link', { name: 'Open Active Link-Up Conversation' })).toBeVisible();

        // Verify the Worker Profile Service Bundle calculator still works while the Sex Worker is Busy (Poke CTA unavailable).
        const busyProfilePage = await enjoyerContext.newPage();
        try {
            await busyProfilePage.goto(workerProfileUrl);
            await expect(busyProfilePage.getByText('Busy', { exact: true })).toBeVisible();
            await expect(busyProfilePage.getByRole('button', { name: /^Poke/ })).toHaveCount(0);
            await expect(busyProfilePage.getByRole('button', { name: 'Send a Poke' })).toHaveCount(0);
            const busyPicker = busyProfilePage.getByRole('group', { name: 'Select Services' });
            await busyPicker.getByRole('button', { name: /Short Time/ }).click();
            await busyPicker.getByRole('button', { name: /1 Hour/ }).click();
            await expect(busyProfilePage.getByText('2 Services selected')).toBeVisible();
            await expect(busyProfilePage.getByText('KES 8,500', { exact: true })).toBeVisible();
            await expect(busyProfilePage.getByRole('region', { name: 'Selected Service Bundle' })).toHaveCount(0);
            await expect(busyProfilePage.getByRole('button', { name: 'Clear', exact: true })).toBeVisible();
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

        // Once location is shared, Sex Worker's On My Way button and Google Maps link are visible without scrolling.
        await expectVisibleWithoutScrolling(
            workerLinkUpSection.getByRole('button', { name: 'On My Way' }),
            'Worker On My Way button after location shared',
        );
        await expectVisibleWithoutScrolling(mapsLink, 'Worker Open in Google Maps link');

        // 7. Sex Worker marks En Route -> marks Arrived -> live map/pin disappears immediately and sharing stops!
        await workerPage.getByRole('button', { name: 'On My Way' }).click();
        await expect(workerPage.getByText('You are En Route.')).toBeVisible();
        await expect(enjoyerPage.getByText('Sex Worker is En Route.')).toBeVisible();
        await expectVisibleWithoutScrolling(
            workerLinkUpSection.getByRole('button', { name: 'Mark Arrived' }),
            'Worker Mark Arrived button',
        );
        await expectVisibleWithoutScrolling(
            enjoyerLinkUpSection.getByRole('button', { name: 'Mark Arrived' }),
            'Enjoyer Mark Arrived button',
        );
        await expectVisibleWithoutScrolling(
            enjoyerLinkUpSection.getByRole('button', { name: 'Stop Sharing Location' }),
            'Enjoyer Stop Sharing Location button while En Route',
        );

        await workerPage.getByRole('button', { name: 'Mark Arrived' }).click();
        await expect(navMap).toHaveCount(0);
        await expect(workerPage.locator('.mpoko-live-pin')).toHaveCount(0);
        await expect(enjoyerPage.getByText(/Streaming Live|Sharing Active/)).toHaveCount(0);
        await expect(workerPage.getByText('Arrival recorded.')).toBeVisible();
        await expectVisibleWithoutScrolling(
            workerLinkUpSection.getByRole('button', { name: 'Mark Completed' }),
            'Worker Mark Completed button',
        );
        await expectVisibleWithoutScrolling(
            enjoyerLinkUpSection.getByRole('button', { name: 'Mark Completed' }),
            'Enjoyer Mark Completed button',
        );

        // 8. Sex Enjoyer marks Completed -> Worker Dashboard updates LIVE from Busy to Offline, and BOTH submit mutual Ratings whose forms disappear cleanly.
        await enjoyerPage.getByRole('button', { name: 'Mark Completed' }).click();
        await expect(workerPage.getByText('Link-Up Completed')).toBeVisible();
        await expect(enjoyerPage.getByText('Link-Up Completed')).toBeVisible();
        await expect(workerLinkUpSection.getByText('You are now Offline and hidden from Scans.')).toBeVisible();
        await expect(workerLinkUpSection.getByRole('button', { name: 'Go Online' })).toBeVisible();
        await expect(enjoyerLinkUpSection.getByText('You are now Offline and hidden from Scans.')).toHaveCount(0);
        await expect(workerLinkUpSection.getByRole('button', { name: 'Propose Another Link-Up' })).toBeVisible();
        await expect(enjoyerLinkUpSection.getByRole('button', { name: 'Propose Another Link-Up' })).toBeVisible();

        await expect(workerDashboardPage.getByText('Currently Busy in an active Link-Up')).toHaveCount(0);
        await expect(workerDashboardPage.getByRole('button', { name: 'Go Online' })).toBeVisible();

        const workerRatingForm = workerPage.locator('form', { has: workerPage.locator('#rating-comment') });
        await expect(workerRatingForm).toContainText('Short Time');
        await expect(workerRatingForm).toContainText('Massage');
        await expect(workerRatingForm).toContainText('KES 6,000');
        await expect(workerRatingForm).toContainText('KES 5,500');
        await expectVisibleWithoutScrolling(
            workerRatingForm.getByRole('button', { name: 'Submit Rating' }),
            'Worker Submit Rating button',
        );

        await workerRatingForm.getByRole('button', { name: 'Rate 5 out of 5' }).click();
        await workerRatingForm.locator('#rating-comment').fill('Respectful and clear communication.');
        await workerRatingForm.getByRole('button', { name: 'Submit Rating' }).click();
        await expect(workerPage.getByText('Rating submitted (5/5)')).toBeVisible();
        await expect(workerRatingForm).toHaveCount(0);

        const enjoyerRatingForm = enjoyerPage.locator('form', { has: enjoyerPage.locator('#rating-comment') });
        await expect(enjoyerRatingForm).toContainText('Short Time');
        await expect(enjoyerRatingForm).toContainText('Massage');
        await expect(enjoyerRatingForm).toContainText('KES 6,000');
        await expect(enjoyerRatingForm).toContainText('KES 5,500');
        await expectVisibleWithoutScrolling(
            enjoyerRatingForm.getByRole('button', { name: 'Submit Rating' }),
            'Enjoyer Submit Rating button',
        );

        await enjoyerRatingForm.getByRole('button', { name: 'Rate 5 out of 5' }).click();
        await enjoyerRatingForm.locator('#rating-comment').fill('Punctual and great Link-Up experience.');
        await enjoyerRatingForm.getByRole('button', { name: 'Submit Rating' }).click();
        await expect(enjoyerPage.getByText('Rating submitted (5/5)')).toBeVisible();
        await expect(enjoyerRatingForm).toHaveCount(0);
    } finally {
        await workerContext.close();
        await enjoyerContext.close();
    }
});
