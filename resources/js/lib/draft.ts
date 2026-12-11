export function clearPostedDraft() {
    const prefix = 'zatudan_draft_posted=';
    const entry = document.cookie.split('; ').find((part) => part.startsWith(prefix));
    if (!entry) {
        return;
    }
    let key = entry.slice(prefix.length);
    try {
        key = decodeURIComponent(key.replace(/\+/g, '%20'));
        localStorage.removeItem(key);
    } catch {
        // A malformed or unavailable store must not block the page.
    }
    document.cookie = 'zatudan_draft_posted=; Path=/; Max-Age=0';
}
