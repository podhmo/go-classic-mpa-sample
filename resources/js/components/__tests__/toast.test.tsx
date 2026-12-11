import { expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-react';

import '../../../static/app.css';
import { toast } from '../../lib/toast';

it('shows a manual popover toast and restores focus after close', async () => {
    await render(<button type="button">trigger</button>);
    const trigger = page.getByRole('button', { name: 'trigger' });
    await trigger.click();

    toast('Saved', { closeLabel: 'Close', regionLabel: 'Notifications' });
    await vi.waitFor(() => {
        expect(document.querySelector('.toast-message')?.textContent).toBe('Saved');
    });

    const region = document.querySelector('.toast-region');
    const toastElement = document.querySelector('.toast');
    expect(region?.getAttribute('role')).toBe('region');
    expect(region?.getAttribute('aria-label')).toBe('Notifications');
    expect(toastElement?.getAttribute('popover')).toBe('manual');
    expect(toastElement?.querySelector('.toast-close')?.textContent).toBe('Close');

    await page.getByRole('button', { name: 'Close' }).click();
    await vi.waitFor(() => {
        expect(document.querySelector('.toast')).toBeNull();
    });
    expect(document.activeElement?.textContent).toBe('trigger');
});
