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

export type InvalidationChange<T> = {
    message: string;
    snapshot: () => T;
    messageForChange?: (before: T, after: T) => string | undefined;
};

function stableSnapshot(value: unknown): string {
    return JSON.stringify(value, (_key, nested) => {
        if (nested && typeof nested === 'object' && !Array.isArray(nested)) {
            return Object.fromEntries(
                Object.keys(nested)
                    .sort()
                    .map((key) => [key, nested[key]]),
            );
        }
        return nested;
    });
}

export function useEventSourceInvalidation<T>(
    eventsUrl: string,
    only: string[],
    decide?: (event: MessageEvent) => InvalidationDecision | undefined,
    change?: InvalidationChange<T>,
) {
    const onlyKey = only.join('\n');
    const decideRef = useRef(decide);
    const changeRef = useRef(change);
    useEffect(() => {
        decideRef.current = decide;
    }, [decide]);
    useEffect(() => {
        changeRef.current = change;
    }, [change]);
    useEffect(() => {
        if (!eventsUrl) {
            return undefined;
        }
        let source: EventSource | undefined;
        let queued: ReturnType<typeof setTimeout> | undefined;
        let pendingAnnouncement: string | undefined;
        let pendingChangeMessage: string | undefined;
        let pendingChangeValue: T | undefined;
        let pendingChangeSnapshot: string | undefined;
        let lost = false;
        const invalidate = () => {
            clearTimeout(queued);
            queued = setTimeout(() => {
                const changeConfig = changeRef.current;
                if (changeConfig) {
                    pendingChangeMessage = changeConfig.message;
                    pendingChangeValue = changeConfig.snapshot();
                    pendingChangeSnapshot = stableSnapshot(pendingChangeValue);
                }
                router.reload({
                    only: onlyKey.split('\n'),
                    onSuccess: () => {
                        if (pendingAnnouncement) {
                            announce(pendingAnnouncement);
                        } else {
                            const currentChange = changeRef.current;
                            if (currentChange && pendingChangeSnapshot !== undefined) {
                                const afterValue = currentChange.snapshot();
                                if (stableSnapshot(afterValue) !== pendingChangeSnapshot) {
                                    announce(
                                        (pendingChangeValue !== undefined &&
                                            currentChange.messageForChange?.(pendingChangeValue, afterValue)) ||
                                            pendingChangeMessage ||
                                            currentChange.message,
                                    );
                                }
                            }
                        }
                    },
                    onFinish: () => {
                        pendingAnnouncement = undefined;
                        pendingChangeMessage = undefined;
                        pendingChangeValue = undefined;
                        pendingChangeSnapshot = undefined;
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
