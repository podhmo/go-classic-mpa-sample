import { Form, Link } from '@inertiajs/react';
import type React from 'react';
import { useMemo, useRef, useState } from 'react';

import { ConfirmDialog } from '../../components/ConfirmDialog';
import { CopyButton } from '../../components/CopyButton';
import { MarkdownEditor, markdownDraftKey } from '../../components/MarkdownEditor';
import { IssueMarkdown } from '../../components/Markdown';
import { writeFetched, writeText } from '../../lib/clipboard';
import { formatDateTime, mergedMessages, text, useEventSourceInvalidation, useSharedProps } from '../../lib/page';
import { AppLayout } from '../../layouts/AppLayout';
import type { HideReason, IssueComment, IssueDetail, Messages, Workspace } from '../../types';

type Props = {
    workspace: Workspace;
    issue: IssueDetail;
    comments: IssueComment[];
    hideReasons: HideReason[];
    nouns: {
        comment: string;
        commentTitle: string;
    };
    urls: {
        index: string;
        edit: string;
        status: string;
        destroy: string;
        markdown: string;
        comments: string;
        events: string;
        issueUrlTemplate: string;
    };
    pageMessages: Messages;
};

function changeData(event: MessageEvent): { target?: number; cause?: string } {
    try {
        const data = JSON.parse(event.data) as { target?: unknown; cause?: unknown };
        return {
            target: typeof data.target === 'number' ? data.target : undefined,
            cause: typeof data.cause === 'string' ? data.cause : undefined,
        };
    } catch {
        return {};
    }
}

function newMutationCause(): string {
    if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return crypto.randomUUID();
    return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`;
}

type CommentItemProps = {
    comment: IssueComment;
    hideReasons: HideReason[];
    issueURLTemplate: string;
    issueID: number;
    locale: string;
    messages: Messages;
    noun: string;
};

function CommentItem({ comment, hideReasons, issueURLTemplate, issueID, locale, messages, noun }: CommentItemProps) {
    const shared = useSharedProps();
    const [editVersion, setEditVersion] = useState<number | null>(null);
    const deleteDialogRef = useRef<HTMLDialogElement>(null);
    const editBag = `comment-edit-${comment.id}`;
    const editErrorId = `comment-edit-error-${comment.id}`;
    const editHintId = `comment-edit-hint-${comment.id}`;
    const editFieldId = `comment-edit-body-${comment.id}`;
    const editDraftKey =
        editVersion === null
            ? undefined
            : markdownDraftKey(comment.urls.update, shared.auth.user?.id ?? null, editFieldId, editVersion);
    const permalinkURL = new URL(
        `${issueURLTemplate.replace('__ID__', String(issueID))}#comment-${comment.id}`,
        window.location.href,
    ).href;

    return (
        <li className={`card comment ${comment.hidden ? 'comment-hidden' : ''}`} id={`comment-${comment.id}`}>
            <header className="comment-meta">
                <span className="comment-author">{text(messages, 'Commented', comment.authorName)}</span>
                <a className="comment-permalink" href={`#comment-${comment.id}`}>
                    <time dateTime={comment.createdAt}>{formatDateTime(comment.createdAt, locale)}</time>
                </a>
                {comment.editedAt && <span className="comment-edited">· {text(messages, 'Edited')}</span>}
                <CopyButton
                    label={text(messages, 'CopyLink')}
                    copiedLabel={text(messages, 'JSCopied')}
                    failedLabel={text(messages, 'JSCopyFailed')}
                    className="copy-btn"
                    accessibleSuffix={text(messages, 'PermalinkPost', noun, comment.id)}
                    onCopy={() => writeText(permalinkURL)}
                />
            </header>

            {editVersion !== null ? (
                <Form
                    method="post"
                    action={comment.urls.update}
                    className="comment-form comment-edit-form"
                    errorBag={editBag}
                    onSuccess={() => setEditVersion(null)}
                >
                    {({ errors, processing }) => (
                        <>
                            <input type="hidden" name="_form" value={editBag} />
                            <input type="hidden" name="version" value={editVersion} />
                            {editDraftKey && <input type="hidden" name="draft_key" value={editDraftKey} />}
                            <div className="field">
                                <label htmlFor={editFieldId}>{text(messages, 'FieldComment')}</label>
                                <MarkdownEditor
                                    id={editFieldId}
                                    rows={6}
                                    required
                                    defaultValue={comment.body}
                                    draftKey={editDraftKey}
                                    issueURLTemplate={issueURLTemplate}
                                    ariaInvalid={Boolean(errors.body)}
                                    ariaDescribedby={`${editErrorId} ${editHintId}`}
                                    targetLabel={text(messages, 'FieldComment')}
                                />
                                <p
                                    className={`field-error ${errors.body ? '' : 'field-error-pending'}`}
                                    id={editErrorId}
                                >
                                    {errors.body}
                                </p>
                                <p className="field-hint" id={editHintId}>
                                    {text(messages, 'MarkdownHint')}
                                </p>
                            </div>
                            <div className="form-actions">
                                <button type="submit" className="btn btn-primary" disabled={processing}>
                                    {text(messages, 'BtnSaveChanges')}
                                </button>
                                <button type="button" className="btn" onClick={() => setEditVersion(null)}>
                                    {text(messages, 'BtnCancel')}
                                </button>
                            </div>
                        </>
                    )}
                </Form>
            ) : comment.hidden ? (
                <>
                    <p className="comment-hidden-note">{text(messages, 'MarkedAs', noun, comment.hiddenReasonText)}</p>
                    <details className="comment-hidden-body">
                        <summary>{text(messages, 'ShowNoun', noun)}</summary>
                        <div className="comment-body markdown-body">
                            <IssueMarkdown source={comment.body} issueURLTemplate={issueURLTemplate} />
                        </div>
                    </details>
                </>
            ) : (
                <div className="comment-body markdown-body">
                    <IssueMarkdown source={comment.body} issueURLTemplate={issueURLTemplate} />
                </div>
            )}

            <div className="comment-actions">
                {editVersion === null && (
                    <button
                        type="button"
                        className="comment-action"
                        aria-label={text(messages, 'AriaEditNoun', noun, comment.id)}
                        onClick={() => setEditVersion(comment.version)}
                    >
                        {text(messages, 'BtnEdit')}
                    </button>
                )}
                {comment.hidden ? (
                    <Form method="post" action={comment.urls.unhide} className="inline-form">
                        <button
                            type="submit"
                            className="comment-action"
                            aria-label={text(messages, 'AriaUnhideNoun', noun, comment.id)}
                        >
                            {text(messages, 'ActUnhide')}
                        </button>
                    </Form>
                ) : (
                    <details className="comment-hide">
                        <summary
                            className="comment-action"
                            aria-label={text(messages, 'AriaHideNoun', noun, comment.id)}
                        >
                            {text(messages, 'ActHide')}
                        </summary>
                        <Form method="post" action={comment.urls.hide} className="hide-form">
                            <label htmlFor={`hide-reason-comment-${comment.id}`}>
                                {text(messages, 'HideReasonLabel')}
                            </label>
                            <select id={`hide-reason-comment-${comment.id}`} name="reason" required defaultValue="">
                                <option value="" disabled>
                                    {text(messages, 'HideSelect')}
                                </option>
                                {hideReasons.map((reason) => (
                                    <option key={reason.value} value={reason.value}>
                                        {reason.label}
                                    </option>
                                ))}
                            </select>
                            <button type="submit" className="comment-action">
                                {text(messages, 'HideNounSubmit', noun)}
                            </button>
                        </Form>
                    </details>
                )}
                <button
                    type="button"
                    className="comment-action comment-action-danger"
                    aria-label={text(messages, 'AriaDeleteNoun', noun, comment.id)}
                    onClick={() => deleteDialogRef.current?.showModal()}
                >
                    {text(messages, 'BtnDelete')}
                </button>
            </div>

            <ConfirmDialog
                action={comment.urls.destroy}
                cancelLabel={text(messages, 'BtnCancel')}
                confirmLabel={text(messages, 'BtnDeleteNoun', noun)}
                description={text(messages, 'DeleteNounConfirm', noun)}
                dialogRef={deleteDialogRef}
                idPrefix={`delete-comment-${comment.id}`}
                title={text(messages, 'DeleteComment', comment.id)}
                warning={text(messages, 'DeleteNounWarn', noun, '')}
            />
        </li>
    );
}

export default function Show({ workspace, issue, comments, hideReasons, nouns, urls, pageMessages }: Props) {
    const shared = useSharedProps();
    const deleteIssueDialogRef = useRef<HTMLDialogElement>(null);
    const statusMutationCause = useMemo(newMutationCause, [issue.id, issue.status]);
    const ownStatusMutationCauseRef = useRef('');
    const messages = mergedMessages(shared.messages, pageMessages);
    const [issueDeleted, setIssueDeleted] = useState(false);
    const commentDraftKey = markdownDraftKey(urls.comments, shared.auth.user?.id ?? null, 'comment-body');
    const issueEntity = text(messages, 'JSNounIssue');
    const issueUpdatedMessage = text(
        messages,
        'JSEntityUpdated',
        issueEntity.charAt(0).toUpperCase() + issueEntity.slice(1),
    );
    useEventSourceInvalidation(
        urls.events,
        ['issue', 'comments'],
        (event) => {
            const change = changeData(event);
            const target = change.target;
            if (event.type === 'delete' && target === issue.id) {
                setIssueDeleted(true);
                return { reload: false, disconnect: true };
            }
            if (
                event.type === 'status' &&
                target === issue.id &&
                change.cause !== undefined &&
                change.cause === ownStatusMutationCauseRef.current
            ) {
                return undefined;
            }
            if (event.type === 'edit' || event.type === 'status') {
                return { announce: issueUpdatedMessage };
            }
            if (
                event.type === 'comment' &&
                target !== undefined &&
                !comments.some((comment) => comment.id === target)
            ) {
                return { announce: text(messages, 'JSNewComment') };
            }
            return undefined;
        },
        {
            message: issueUpdatedMessage,
            snapshot: () => ({ issue, comments }),
            messageForChange: (before, after) => {
                const beforeCommentIDs = new Set(before.comments.map((comment) => comment.id));
                if (after.comments.some((comment) => !beforeCommentIDs.has(comment.id))) {
                    return text(messages, 'JSNewComment');
                }
                return undefined;
            },
        },
    );

    return (
        <AppLayout workspace={workspace}>
            <nav className="breadcrumb" aria-label={text(messages, 'BreadcrumbAria')}>
                <ol>
                    <li>
                        <Link href={urls.index}>{text(messages, 'LayoutNavIssues')}</Link>
                    </li>
                    <li>
                        <a href="#" aria-current="page">
                            #{issue.id}
                        </a>
                    </li>
                </ol>
            </nav>

            <article className="card issue-detail" id="issue-article">
                <header className="issue-detail-head">
                    <div className="issue-title-row">
                        <span className={`badge badge-${issue.status}`}>
                            {text(messages, issue.status === 'open' ? 'StatusOpen' : 'StatusClosed')}
                        </span>
                        <h1>
                            {issue.title} <span className="issue-num">#{issue.id}</span>
                        </h1>
                    </div>
                    {issue.labels.length > 0 && (
                        <div className="issue-labels">
                            {issue.labels.map((label) => (
                                <Link
                                    key={label.id}
                                    className="label-badge"
                                    style={{ '--label-color': label.color } as React.CSSProperties}
                                    href={`${urls.index}?status=all&label=${label.id}`}
                                >
                                    {label.name}
                                </Link>
                            ))}
                        </div>
                    )}
                    <p className="issue-meta" id="issue-meta">
                        {text(messages, 'MetaOpenedBy', issue.authorName)}{' '}
                        <time dateTime={issue.createdAt}>{formatDateTime(issue.createdAt, shared.locale)}</time> ·{' '}
                        {text(messages, 'MetaLastUpdated')}{' '}
                        <time dateTime={issue.updatedAt}>{formatDateTime(issue.updatedAt, shared.locale)}</time>
                    </p>
                </header>

                {issue.body ? (
                    <div className="issue-body markdown-body">
                        <IssueMarkdown source={issue.body} issueURLTemplate={urls.issueUrlTemplate} />
                    </div>
                ) : (
                    <div className="issue-body issue-body-empty">
                        <em>{text(messages, 'NoDescription')}</em>
                    </div>
                )}

                <div className="issue-actions">
                    <Link className="btn" href={urls.edit}>
                        {text(messages, 'BtnEdit')}
                    </Link>
                    <Form
                        method="post"
                        action={urls.status}
                        className="inline-form"
                        onStart={() => {
                            ownStatusMutationCauseRef.current = statusMutationCause;
                        }}
                    >
                        <input type="hidden" name="status" value={issue.status === 'open' ? 'closed' : 'open'} />
                        <input type="hidden" name="cause" value={statusMutationCause} />
                        <button type="submit" className="btn">
                            {text(messages, issue.status === 'open' ? 'IssueClose' : 'IssueReopen')}
                        </button>
                    </Form>
                    <CopyButton
                        label={text(messages, 'CopyMarkdown')}
                        copiedLabel={text(messages, 'JSCopied')}
                        failedLabel={text(messages, 'JSCopyFailed')}
                        onCopy={() =>
                            writeFetched(async () => {
                                const response = await fetch(urls.markdown);
                                if (!response.ok) {
                                    throw new Error(`markdown fetch failed: ${response.status}`);
                                }
                                return response.text();
                            })
                        }
                    />
                    <button
                        type="button"
                        className="btn btn-danger"
                        onClick={() => deleteIssueDialogRef.current?.showModal()}
                    >
                        {text(messages, 'BtnDelete')}
                    </button>
                </div>

                <ConfirmDialog
                    action={urls.destroy}
                    cancelLabel={text(messages, 'BtnCancel')}
                    confirmLabel={text(messages, 'BtnDeleteIssue')}
                    description={text(messages, 'IssueDeleteWarn')}
                    dialogRef={deleteIssueDialogRef}
                    idPrefix="delete-issue"
                    title={text(messages, 'DialogDeleteIssueT', issue.id)}
                />
            </article>

            {issueDeleted && (
                <p className="card" role="alert">
                    {text(messages, 'JSNounDeleted', text(messages, 'JSNounIssue'))}{' '}
                    <Link href={urls.index}>{text(messages, 'JSBackTo', text(messages, 'JSListIssues'))}</Link>
                </p>
            )}

            <section id="comments" className="comments">
                <h2>
                    {text(messages, 'CommentsHeading')}
                    {comments.length > 0 && <span className="comment-count"> ({comments.length})</span>}
                </h2>

                {comments.length > 0 ? (
                    <ol className="comment-list" role="list">
                        {comments.map((comment) => (
                            <CommentItem
                                key={comment.id}
                                comment={comment}
                                hideReasons={hideReasons}
                                issueURLTemplate={urls.issueUrlTemplate}
                                issueID={issue.id}
                                locale={shared.locale}
                                messages={messages}
                                noun={nouns.comment}
                            />
                        ))}
                    </ol>
                ) : (
                    <p className="muted">{text(messages, 'CommentsEmpty')}</p>
                )}

                <Form
                    method="post"
                    action={urls.comments}
                    className="comment-form card"
                    errorBag="comment-create"
                    resetOnSuccess
                >
                    {({ errors, processing }) => (
                        <>
                            <input type="hidden" name="_form" value="comment-create" />
                            <input type="hidden" name="draft_key" value={commentDraftKey} />
                            <div className="field">
                                <label htmlFor="comment-body">{text(messages, 'CommentFormLabel')}</label>
                                <MarkdownEditor
                                    id="comment-body"
                                    rows={4}
                                    required
                                    defaultValue=""
                                    draftKey={commentDraftKey}
                                    issueURLTemplate={urls.issueUrlTemplate}
                                    ariaInvalid={Boolean(errors.body)}
                                    ariaDescribedby="comment-error comment-hint"
                                    targetLabel={text(messages, 'CommentFormLabel')}
                                />
                                <p
                                    className={`field-error ${errors.body ? '' : 'field-error-pending'}`}
                                    id="comment-error"
                                >
                                    {errors.body}
                                </p>
                                <p className="field-hint" id="comment-hint">
                                    {text(messages, 'MarkdownHint')}
                                    {shared.auth.user
                                        ? ` ${text(messages, 'PostingAs', shared.auth.user.name)}`
                                        : ` ${text(messages, 'PostingAnonPre')}${text(messages, 'LoginLink')}${text(messages, 'PostingAnonTail')}`}
                                </p>
                            </div>
                            <div className="form-actions">
                                <button type="submit" className="btn btn-primary" disabled={processing}>
                                    {text(messages, 'BtnComment')}
                                </button>
                            </div>
                        </>
                    )}
                </Form>
            </section>

            <a className="back-to-top" href="#main-content" aria-label={text(messages, 'BackToTopAria')}>
                {text(messages, 'BackToTop')}
            </a>
        </AppLayout>
    );
}
