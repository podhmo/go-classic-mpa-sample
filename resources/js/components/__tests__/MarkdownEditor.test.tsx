import { expect, it, vi } from 'vitest';
import { page } from 'vitest/browser';
import { render } from 'vitest-browser-react';

import { MarkdownEditor } from '../MarkdownEditor';

vi.mock('../../lib/page', async (importOriginal) => {
    const actual = await importOriginal<typeof import('../../lib/page')>();
    return {
        ...actual,
        useSharedProps: () => ({
            messages: {
                JSWrite: 'Write',
                JSWriteFor: 'Write %[1]s',
                JSPreview: 'Preview',
                JSPreviewFor: 'Preview %[1]s',
                JSPreviewEmpty: 'Nothing to preview.',
            },
        }),
    };
});

it('stores a draft and previews markdown with the shared renderer', async () => {
    localStorage.clear();
    await render(
        <form>
            <MarkdownEditor
                id="f-body"
                rows={5}
                defaultValue=""
                draftKey="draft:component-test"
                issueURLTemplate="/w/default/issues/__ID__"
                targetLabel="Body"
            />
        </form>,
    );

    await page.getByRole('textbox').fill('**bold**');
    expect(localStorage.getItem('draft:component-test')).toBe('**bold**');

    await page.getByRole('tab', { name: 'Preview Body' }).click();
    const preview = document.querySelector('.markdown-preview');
    expect(preview?.querySelector('strong')?.textContent).toBe('bold');
});
