let region: HTMLDivElement | undefined;
let announceTimer: ReturnType<typeof setTimeout> | undefined;
let lastMessage = '';

export function ensurePoliteRegion(): HTMLDivElement | undefined {
    if (typeof document === 'undefined') return undefined;
    if (!region) {
        region = document.createElement('div');
        region.setAttribute('aria-live', 'polite');
        region.setAttribute('aria-atomic', 'true');
        region.className = 'visually-hidden';
        document.body.append(region);
    }
    return region;
}

export function announce(message: string) {
    const target = ensurePoliteRegion();
    if (!target) return;
    if (message === lastMessage) message += ' ';
    lastMessage = message;
    clearTimeout(announceTimer);
    target.textContent = '';
    announceTimer = setTimeout(() => {
        target.textContent = message;
    }, 100);
}
