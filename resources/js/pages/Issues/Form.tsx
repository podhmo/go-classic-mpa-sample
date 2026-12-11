import { Form, Link } from '@inertiajs/react';
import type React from 'react';

import { MarkdownEditor, markdownDraftKey } from '../../components/MarkdownEditor';
import { mergedMessages, text, useSharedProps } from '../../lib/page';
import { AppLayout } from '../../layouts/AppLayout';
import type { Label, Messages, Workspace } from '../../types';

type Props = {
    workspace: Workspace;
    input: {
        title: string;
        body: string;
        labelIds: number[];
        expectedVersion: number;
    };
    labels: Label[];
    urls: {
        action: string;
        index: string;
        detail: string;
        issueUrlTemplate: string;
    };
    heading: string;
    submitLabel: string;
    pageMessages: Messages;
};

export default function IssueForm({ workspace, input, labels, urls, heading, submitLabel, pageMessages }: Props) {
    const shared = useSharedProps();
    const messages = mergedMessages(shared.messages, pageMessages);
    const cancelURL = urls.detail || urls.index;
    const bodyDraftKey = markdownDraftKey(
        urls.action,
        shared.auth.user?.id ?? null,
        'f-body',
        input.expectedVersion > 0 ? input.expectedVersion : undefined,
    );

    return (
        <AppLayout workspace={workspace}>
            <div className="page-head">
                <h1>{heading}</h1>
            </div>

            <Form method="post" action={urls.action} className="card issue-form">
                {({ errors, processing }) => (
                    <>
                        {input.expectedVersion > 0 && (
                            <input type="hidden" name="version" value={input.expectedVersion} />
                        )}
                        <input type="hidden" name="draft_key" value={bodyDraftKey} />
                        <p className="form-note" dangerouslySetInnerHTML={{ __html: text(messages, 'FormNoteHTML') }} />
                        {errors.version && (
                            <p className="field-error" role="alert">
                                {errors.version}
                            </p>
                        )}

                        <div className="field">
                            <label htmlFor="f-title">
                                {text(messages, 'FieldTitle')}{' '}
                                <span className="req" aria-hidden="true">
                                    *
                                </span>
                            </label>
                            <input
                                type="text"
                                id="f-title"
                                name="title"
                                defaultValue={input.title}
                                maxLength={200}
                                required
                                aria-invalid={Boolean(errors.title)}
                                aria-describedby="f-title-error"
                            />
                            <p
                                className={`field-error ${errors.title ? '' : 'field-error-pending'}`}
                                id="f-title-error"
                            >
                                {errors.title}
                            </p>
                        </div>

                        <div className="field">
                            <label htmlFor="f-body">{text(messages, 'FieldBody')}</label>
                            <MarkdownEditor
                                id="f-body"
                                rows={10}
                                defaultValue={input.body}
                                draftKey={bodyDraftKey}
                                issueURLTemplate={urls.issueUrlTemplate}
                                ariaInvalid={Boolean(errors.body)}
                                ariaDescribedby="f-body-hint"
                                targetLabel={text(messages, 'FieldBody')}
                            />
                            {errors.body && (
                                <p className="field-error" id="f-body-error">
                                    {errors.body}
                                </p>
                            )}
                            <p className="field-hint" id="f-body-hint">
                                {text(messages, 'MarkdownHintBreaks')}
                            </p>
                        </div>

                        {labels.length > 0 && (
                            <fieldset className="field label-picker">
                                <legend>{text(messages, 'LayoutNavLabels')}</legend>
                                {labels.map((label) => (
                                    <label className="label-option" htmlFor={`label-${label.id}`} key={label.id}>
                                        <input
                                            type="checkbox"
                                            id={`label-${label.id}`}
                                            name="label_id[]"
                                            value={label.id}
                                            defaultChecked={input.labelIds.includes(label.id)}
                                        />
                                        <span
                                            className="label-badge"
                                            style={{ '--label-color': label.color } as React.CSSProperties}
                                        >
                                            {label.name}
                                        </span>
                                    </label>
                                ))}
                            </fieldset>
                        )}

                        <div className="form-actions">
                            <Link className="btn btn-quiet" href={cancelURL}>
                                {text(messages, 'BtnCancel')}
                            </Link>
                            <button type="submit" className="btn btn-primary" disabled={processing}>
                                {submitLabel}
                            </button>
                        </div>
                    </>
                )}
            </Form>
        </AppLayout>
    );
}
