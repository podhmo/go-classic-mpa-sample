import type React from 'react';
import { useEffect, useRef, useState } from 'react';

import { text, useSharedProps } from '../lib/page';
import { IssueMarkdown } from './Markdown';

type MarkdownEditorProps = {
    ariaDescribedby?: string;
    ariaInvalid?: boolean;
    defaultValue: string;
    draftKey?: string;
    id: string;
    issueURLTemplate: string;
    required?: boolean;
    rows: number;
    targetLabel: string;
};

export function markdownDraftKey(action: string, userID: number | null, fieldID: string, version?: number) {
    const path = new URL(action, window.location.origin).pathname;
    const identity = version ? `${fieldID}:version=${version}` : fieldID;
    return `draft:${userID ?? 'anonymous'}:${path}:${identity}`;
}

export function MarkdownEditor({
    ariaDescribedby,
    ariaInvalid,
    defaultValue,
    draftKey,
    id,
    issueURLTemplate,
    required,
    rows,
    targetLabel,
}: MarkdownEditorProps) {
    const shared = useSharedProps();
    const messages = shared.messages;
    const [value, setValue] = useState(defaultValue);
    const [mode, setMode] = useState<'write' | 'preview'>('write');
    const textareaRef = useRef<HTMLTextAreaElement>(null);
    const writeTabID = `${id}-write-tab`;
    const previewTabID = `${id}-preview-tab`;
    const previewPanelID = `${id}-preview-panel`;

    useEffect(() => {
        if (!draftKey) {
            return;
        }
        try {
            const saved = localStorage.getItem(draftKey);
            if (saved !== null && saved !== defaultValue) {
                setValue(saved);
            }
        } catch {
            // Private-mode storage failures must not break typing.
        }
        // Draft restoration is intentionally mount-scoped: server props changing
        // after validation or SSE must not overwrite the local draft.
    }, [draftKey]);

    useEffect(() => {
        const textarea = textareaRef.current;
        const form = textarea?.closest('form');
        if (!textarea || !form) {
            return undefined;
        }
        let resetting = false;
        const onReset = () => {
            // Inertia resets fields manually before emitting this event. A native
            // reset additionally clears the browser's :user-invalid interaction
            // state after a successful submit.
            if (!resetting) {
                resetting = true;
                form.reset();
                resetting = false;
            }
            queueMicrotask(() => {
                if (draftKey) {
                    try {
                        localStorage.removeItem(draftKey);
                    } catch {
                        // Ignore storage failures.
                    }
                }
                setValue(defaultValue);
                setMode('write');
            });
        };
        form.addEventListener('reset', onReset);
        return () => form.removeEventListener('reset', onReset);
    }, [defaultValue, draftKey]);

    const saveDraft = (next: string) => {
        setValue(next);
        if (!draftKey) {
            return;
        }
        try {
            localStorage.setItem(draftKey, next);
        } catch {
            // Private-mode quota failures must not break typing.
        }
    };

    const activate = (next: 'write' | 'preview', focus = false) => {
        setMode(next);
        if (focus) {
            document.getElementById(next === 'write' ? writeTabID : previewTabID)?.focus();
        }
    };

    const onTablistKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
        if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') {
            return;
        }
        event.preventDefault();
        activate(event.key === 'ArrowRight' ? 'preview' : 'write', true);
    };

    const onTextareaKeyDown = (event: React.KeyboardEvent<HTMLTextAreaElement>) => {
        if (event.key !== 'Enter' || !(event.metaKey || event.ctrlKey)) {
            return;
        }
        event.preventDefault();
        event.currentTarget.form?.requestSubmit();
    };

    return (
        <>
            <div className="markdown-tabs" role="tablist" aria-label={targetLabel} onKeyDown={onTablistKeyDown}>
                <button
                    type="button"
                    className="markdown-tab"
                    role="tab"
                    id={writeTabID}
                    aria-selected={mode === 'write'}
                    aria-label={text(messages, 'JSWriteFor', targetLabel)}
                    tabIndex={mode === 'write' ? 0 : -1}
                    onClick={() => activate('write')}
                >
                    {text(messages, 'JSWrite')}
                </button>
                <button
                    type="button"
                    className="markdown-tab"
                    role="tab"
                    id={previewTabID}
                    aria-selected={mode === 'preview'}
                    aria-label={text(messages, 'JSPreviewFor', targetLabel)}
                    tabIndex={mode === 'preview' ? 0 : -1}
                    onClick={() => activate('preview')}
                >
                    {text(messages, 'JSPreview')}
                </button>
            </div>
            <textarea
                ref={textareaRef}
                id={id}
                name="body"
                rows={rows}
                required={required}
                value={value}
                hidden={mode === 'preview'}
                aria-invalid={ariaInvalid}
                aria-describedby={ariaDescribedby}
                onChange={(event) => saveDraft(event.currentTarget.value)}
                onKeyDown={onTextareaKeyDown}
            />
            <div
                className={`markdown-preview markdown-body ${value.trim() === '' ? 'markdown-preview-empty' : ''}`}
                id={previewPanelID}
                role="tabpanel"
                aria-labelledby={previewTabID}
                hidden={mode === 'write'}
                tabIndex={0}
            >
                {value.trim() === '' ? (
                    text(messages, 'JSPreviewEmpty')
                ) : (
                    <IssueMarkdown source={value} issueURLTemplate={issueURLTemplate} />
                )}
            </div>
        </>
    );
}
