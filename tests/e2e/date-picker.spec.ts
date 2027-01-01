import { expect, test } from '@playwright/test';

import { createMobileContext, createRunId, createTestPassword } from './helpers';

test('date chooser has visible dark-theme icon, blocks future dates, and lets users pick birth dates intuitively', async ({
    browser,
}) => {
    const runId = createRunId('datepicker');
    const context = await createMobileContext(browser);

    try {
        const page = await context.newPage();
        await page.goto('/register');

        // 1. Calendar trigger icon is clearly visible with high contrast on dark background.
        const calendarButton = page.getByRole('button', { name: 'Open calendar date picker' });
        await expect(calendarButton).toBeVisible();

        const [r, g, b] = await calendarButton.evaluate((el) => {
            const canvas = document.createElement('canvas');
            canvas.width = 1;
            canvas.height = 1;
            const ctx = canvas.getContext('2d')!;
            ctx.fillStyle = getComputedStyle(el).color;
            ctx.fillRect(0, 0, 1, 1);
            const [red, green, blue] = ctx.getImageData(0, 0, 1, 1).data;
            return [red, green, blue];
        });
        expect(Math.max(r, g, b)).toBeGreaterThan(200);

        // 2. Typing a future date is rejected immediately and never populates the submitted value.
        const dobInput = page.locator('#date_of_birth');
        const hiddenDobInput = page.locator('input[type="hidden"][name="date_of_birth"]');
        const futureYear = new Date().getUTCFullYear() + 2;

        await dobInput.fill(`${futureYear}-05-14`);
        await dobInput.blur();
        await expect(page.getByRole('alert')).toContainText('Future dates are not allowed.');
        await expect(hiddenDobInput).toHaveValue('');

        // 3. Opening the calendar shows Month and Year pickers with no future years.
        await calendarButton.click();
        const dialog = page.getByRole('dialog', { name: 'Choose date' });
        await expect(dialog).toBeVisible();

        // Next month button is disabled at the latest allowed month.
        await expect(dialog.getByRole('button', { name: 'Next month' })).toBeDisabled();

        const yearButton = dialog.getByRole('button', { name: 'Year', exact: true });
        const monthButton = dialog.getByRole('button', { name: 'Month', exact: true });

        await yearButton.click();
        const yearList = dialog.getByRole('listbox', { name: 'Choose year' });
        await expect(yearList).toBeVisible();
        const yearValues = await yearList
            .locator('button[data-year]')
            .evaluateAll((buttons) => buttons.map((button) => Number(button.getAttribute('data-year'))));
        const currentYear = new Date().getUTCFullYear();
        expect(Math.max(...yearValues)).toBeLessThanOrEqual(currentYear - 18);
        expect(yearValues).not.toContain(currentYear);
        expect(yearValues).not.toContain(currentYear + 1);

        // 4. User intuitively picks Year, hovers Month to see visual highlight, picks Month & Day, and registers.
        await yearList.locator('button[data-year="1997"]').click();

        await monthButton.click();
        const monthList = dialog.getByRole('listbox', { name: 'Choose month' });
        await expect(monthList).toBeVisible();

        const mayOption = monthList.locator('button[data-month="5"]');
        const bgBeforeHover = await mayOption.evaluate((el) => getComputedStyle(el).backgroundColor);
        await mayOption.hover();
        await expect
            .poll(() => mayOption.evaluate((el) => getComputedStyle(el).backgroundColor))
            .not.toBe(bgBeforeHover);

        await mayOption.click();
        await dialog.locator('button[data-date="1997-05-14"]').click();

        await expect(dialog).toBeHidden();
        await expect(dobInput).toHaveValue('14 May 1997');
        await expect(hiddenDobInput).toHaveValue('1997-05-14');

        await page.locator('input[name="role"][value="sex_enjoyer"]').check();
        await page.fill('#display_name', `Tamu ${runId}`);
        await page.fill('#email', `datepicker-${runId}@example.com`);
        const password = createTestPassword();
        await page.fill('#password', password);
        await page.fill('#password_confirmation', password);
        await page.getByRole('button', { name: 'Create Account' }).click();

        await expect(page).toHaveURL(/\/scan/);
    } finally {
        await context.close();
    }
});
