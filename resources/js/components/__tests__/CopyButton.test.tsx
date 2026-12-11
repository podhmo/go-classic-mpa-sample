import { expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-react';

import '../../../static/app.css';
import { CopyButton } from '../CopyButton';

function renderCopyButton(onCopy: () => Promise<boolean>) {
    return render(
        <CopyButton label="Copy as markdown" copiedLabel="Copied" failedLabel="Copy failed" onCopy={onCopy} />,
    );
}

it('shows copied feedback in the shared visible live status', async () => {
    await renderCopyButton(async () => true);

    await page.getByRole('button', { name: 'Copy as markdown' }).click();
    await vi.waitFor(() => {
        expect(document.querySelector('.copy-tip')?.textContent).toBe('Copied');
    });
    expect(document.querySelector('button')?.getAttribute('data-copied')).toBe('');
    expect(document.querySelector('button')?.getAttribute('data-failed')).toBeNull();
});

it('shows failure feedback without disabling retry', async () => {
    await renderCopyButton(async () => false);

    const button = document.querySelector('button');
    await page.getByRole('button', { name: 'Copy as markdown' }).click();
    await vi.waitFor(() => {
        expect(document.querySelector('.copy-tip')?.textContent).toBe('Copy failed');
    });
    expect(button?.getAttribute('data-failed')).toBe('');
    expect(button?.hasAttribute('disabled')).toBe(false);
});

it('supports copy-link styling and a hidden accessible target suffix', async () => {
    await render(
        <CopyButton
            label="copy link"
            copiedLabel="Copied"
            failedLabel="Copy failed"
            className="copy-btn"
            accessibleSuffix="(comment 2)"
            onCopy={async () => true}
        />,
    );

    const button = page.getByRole('button', { name: 'copy link (comment 2)' }).element();
    expect(button.getAttribute('class')).toBe('copy-btn');
    expect(button.querySelector('.visually-hidden')?.textContent).toBe(' (comment 2)');
});
