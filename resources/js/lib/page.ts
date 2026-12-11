import { router, usePage } from '@inertiajs/react';
import { useEffect, useRef } from 'react';

import { announce } from './announce';
import type { Messages, SharedProps } from '../types';

export function useSharedProps(): SharedProps {
    return usePage().props as unknown as SharedProps;
}

export function text(messages: Messages, key: string, ...args: Array<string | number>): string {
    const message = messages[key] ?? key;
    let index = 0;
    return message.replace(/%\[(\d+)\][sd]|%[sd]/g, (match, position: string | undefined) => {
        const argumentIndex = position ? Number(position) - 1 : index++;
        return String(args[argumentIndex] ?? '');
    });
}

export function mergedMessages(shared: Messages, page: Messages): Messages {
    return { ...shared, ...page };
}

export function formatDateTime(value: string, locale: string): string {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) {
        return value;
    }
    return new Intl.DateTimeFormat(locale === 'ja' ? 'ja-JP' : 'en-US', {
        year: 'numeric',
        month: locale === 'ja' ? 'numeric' : 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit',
    }).format(date);
}

const changeEvents = ['new', 'edit', 'status', 'comment', 'delete', 'remove', 'resync'];

export type InvalidationDecision = {
    announce?: string;
    reload?: boolean;
    disconnect?: boolean;
};

export function useEventSourceInvalidation(
    eventsUrl: string,
    only: string[],
    decide?: (event: MessageEvent) => InvalidationDecision | undefined,
) {
    const onlyKey = only.join('\n');
    const decideRef = useRef(decide);
    useEffect(() => {
        decideRef.current = decide;
    }, [decide]);
    useEffect(() => {
        if (!eventsUrl) {
            return undefined;
        }
        let source: EventSource | undefined;
        let queued: ReturnType<typeof setTimeout> | undefined;
        let pendingAnnouncement: string | undefined;
        let lost = false;
        const invalidate = () => {
            clearTimeout(queued);
            queued = setTimeout(() => {
                router.reload({
                    only: onlyKey.split('\n'),
                    onSuccess: () => {
                        if (pendingAnnouncement) announce(pendingAnnouncement);
                    },
                    onFinish: () => {
                        pendingAnnouncement = undefined;
                    },
                });
            }, 120);
        };
        const disconnect = () => {
            source?.close();
            source = undefined;
        };
        const handleEvent = (event: MessageEvent) => {
            const decision = decideRef.current?.(event);
            if (decision?.disconnect) {
                disconnect();
                if (decision.announce) announce(decision.announce);
                return;
            }
            if (decision?.reload === false) {
                if (decision.announce) announce(decision.announce);
                return;
            }
            if (decision?.announce) {
                pendingAnnouncement = decision.announce;
            }
            invalidate();
        };
        const connect = () => {
            if (source || document.visibilityState === 'hidden') {
                return;
            }
            source = new EventSource(eventsUrl);
            for (const event of changeEvents) {
                source.addEventListener(event, handleEvent);
            }
            source.onerror = () => {
                lost = true;
            };
            source.onopen = () => {
                if (lost) {
                    invalidate();
                }
                lost = false;
            };
        };
        const onVisibilityChange = () => {
            if (document.visibilityState === 'hidden') {
                disconnect();
                return;
            }
            lost = true;
            connect();
        };
        connect();
        document.addEventListener('visibilitychange', onVisibilityChange);
        return () => {
            clearTimeout(queued);
            document.removeEventListener('visibilitychange', onVisibilityChange);
            disconnect();
        };
    }, [eventsUrl, onlyKey]);
}
