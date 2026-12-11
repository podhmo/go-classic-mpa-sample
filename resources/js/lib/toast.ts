import { announce } from './announce';

const DISMISS_MS = 8000;
const STACK_GAP_PX = 8;
const REMOVE_DELAY_MS = 220;

type ToastLabels = {
    closeLabel: string;
    regionLabel: string;
};

let region: HTMLDivElement | undefined;
let restoreFocus: HTMLElement | null = null;

function toastRegion(labels: ToastLabels): HTMLDivElement {
    if (!region) {
        region = document.createElement('div');
        region.setAttribute('role', 'region');
        region.className = 'toast-region';
        document.body.append(region);
    }
    region.setAttribute('aria-label', labels.regionLabel);
    return region;
}

function restack() {
    if (!region) return;
    let lift = 0;
    for (const toast of region.querySelectorAll<HTMLElement>('.toast')) {
        toast.style.setProperty('--toast-lift', `${lift}px`);
        lift += toast.offsetHeight + STACK_GAP_PX;
    }
}

function dismiss(toast: HTMLElement) {
    if (!region) return;
    const next = [...region.querySelectorAll<HTMLElement>('.toast')].find((item) => item !== toast);
    const hadFocus = toast.contains(document.activeElement);
    const drop = () => {
        toast.remove();
        restack();
        if (!hadFocus) return;
        const nextClose = next?.querySelector('.toast-close');
        if (nextClose instanceof HTMLElement) {
            nextClose.focus();
        } else if (restoreFocus?.isConnected) {
            restoreFocus.focus();
        }
    };
    const popoverToast = toast as HTMLElement & {
        hidePopover?: () => void;
    };
    if (typeof popoverToast.hidePopover === 'function' && toast.matches(':popover-open')) {
        toast.addEventListener('toggle', () => setTimeout(drop, REMOVE_DELAY_MS), { once: true });
        popoverToast.hidePopover();
    } else {
        drop();
    }
}

export function toast(message: string, labels: ToastLabels) {
    const ariaDocument = document as Document & {
        ariaNotify?: (message: string) => void;
    };
    if (typeof ariaDocument.ariaNotify === 'function') {
        ariaDocument.ariaNotify.call(document, message);
    } else {
        announce(message);
    }

    if (!region || !region.contains(document.activeElement)) {
        restoreFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    }
    const element = document.createElement('div');
    element.className = 'toast';
    element.setAttribute('popover', 'manual');

    const text = document.createElement('p');
    text.className = 'toast-message';
    text.textContent = message;

    const close = document.createElement('button');
    close.type = 'button';
    close.className = 'toast-close';
    close.textContent = labels.closeLabel;
    close.addEventListener('click', () => dismiss(element));

    element.append(text, close);
    toastRegion(labels).append(element);
    const popoverElement = element as HTMLElement & {
        showPopover?: () => void;
    };
    if (typeof popoverElement.showPopover === 'function') popoverElement.showPopover();
    restack();

    const expire = () => {
        if (element.contains(document.activeElement)) {
            element.addEventListener('focusout', () => setTimeout(expire, 500), { once: true });
            return;
        }
        dismiss(element);
    };
    setTimeout(expire, DISMISS_MS);
}
