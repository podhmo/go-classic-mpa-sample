import { useEffect, useRef, useState } from 'react';

let lastMessage = '';

type Feedback = {
    ok: boolean;
    message: string;
};

export function CopyButton({
    label,
    copiedLabel,
    failedLabel,
    onCopy,
    className = 'btn',
    accessibleSuffix,
}: {
    label: string;
    copiedLabel: string;
    failedLabel: string;
    onCopy: () => Promise<boolean>;
    className?: string;
    accessibleSuffix?: string;
}) {
    const [feedback, setFeedback] = useState<Feedback | null>(null);
    const timerRef = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
    const sequenceRef = useRef(0);

    useEffect(() => {
        return () => clearTimeout(timerRef.current);
    }, []);

    const report = (ok: boolean) => {
        clearTimeout(timerRef.current);
        let message = ok ? copiedLabel : failedLabel;
        if (message === lastMessage) message += '\u00a0';
        lastMessage = message;
        setFeedback({ ok, message });
        timerRef.current = setTimeout(() => setFeedback(null), 2000);
    };

    return (
        <span className="copy-wrap">
            <button
                type="button"
                className={className}
                data-copied={feedback?.ok ? '' : undefined}
                data-failed={feedback && !feedback.ok ? '' : undefined}
                onClick={() => {
                    const sequence = ++sequenceRef.current;
                    void onCopy().then((ok) => {
                        if (sequence === sequenceRef.current) report(ok);
                    });
                }}
            >
                {label}
                {accessibleSuffix && <span className="visually-hidden"> {accessibleSuffix}</span>}
            </button>
            <span className="copy-tip" role="status">
                {feedback?.message ?? ''}
            </span>
        </span>
    );
}
