function legacyCopy(text: string): boolean {
    const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const field = document.createElement('textarea');
    field.value = text;
    field.setAttribute('readonly', '');
    field.style.cssText = 'position:fixed;inset-block-start:0;opacity:0';
    document.body.append(field);
    field.select();
    try {
        return document.execCommand('copy');
    } finally {
        field.remove();
        previousFocus?.focus({ preventScroll: true });
    }
}

export async function writeText(text: string): Promise<boolean> {
    try {
        await navigator.clipboard.writeText(text);
        return true;
    } catch {
        return legacyCopy(text);
    }
}

export async function writeFetched(text: () => Promise<string>): Promise<boolean> {
    if ('ClipboardItem' in window && navigator.clipboard?.write) {
        try {
            await navigator.clipboard.write([
                new ClipboardItem({
                    'text/plain': text().then((value) => new Blob([value], { type: 'text/plain' })),
                }),
            ]);
            return true;
        } catch {
            // Fall through to the plain path. Either the fetch failed or the
            // browser denied the richer clipboard write.
        }
    }
    try {
        return await writeText(await text());
    } catch {
        return false;
    }
}
