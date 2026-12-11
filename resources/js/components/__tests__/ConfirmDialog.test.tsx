import { useRef } from 'react';
import { expect, it } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-react';

import '../../../static/app.css';
import { ConfirmDialog } from '../ConfirmDialog';

function Harness() {
    const dialogRef = useRef<HTMLDialogElement | null>(null);
    return (
        <>
            <button type="button" onClick={() => dialogRef.current?.showModal()}>
                open delete dialog
            </button>
            <ConfirmDialog
                action="/w/default/issues/1/delete"
                cancelLabel="Cancel"
                confirmLabel="Delete issue"
                description="Delete issue 1?"
                dialogRef={dialogRef}
                idPrefix="delete-issue"
                title="Delete issue"
                warning="This cannot be undone."
            />
        </>
    );
}

it('opens accessibly and cancel closes without submitting', async () => {
    await render(<Harness />);

    await page.getByRole('button', { name: 'open delete dialog' }).click();
    const dialog = document.querySelector('dialog');
    expect(dialog?.open).toBe(true);
    expect(dialog?.getAttribute('aria-labelledby')).toBe('delete-issue-title');
    expect(dialog?.getAttribute('aria-describedby')).toBe('delete-issue-description delete-issue-warning');
    expect(document.getElementById('delete-issue-title')?.textContent).toBe('Delete issue');
    await expect.element(dialog).toMatchScreenshot('confirm-dialog', {
        comparatorName: 'pixelmatch',
        comparatorOptions: { allowedMismatchedPixelRatio: 0.001 },
    });

    await page.getByRole('button', { name: 'Cancel' }).click();
    expect(dialog?.open).toBe(false);
});
