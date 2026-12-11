import { Form, Link } from '@inertiajs/react';
import type React from 'react';

import { IssueMarkdown } from '../../components/Markdown';
import { formatDateTime, mergedMessages, text, useEventSourceInvalidation, useSharedProps } from '../../lib/page';
import { AppLayout } from '../../layouts/AppLayout';
import type { IssueComment, IssueDetail, Messages, Workspace } from '../../types';

type Props = {
    workspace: Workspace;
    issue: IssueDetail;
    comments: IssueComment[];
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

async function copyMarkdown(url: string) {
    const response = await fetch(url);
    if (!response.ok) {
        throw new Error(`markdown fetch failed: ${response.status}`);
    }
    await navigator.clipboard.writeText(await response.text());
}

export default function Show({ workspace, issue, comments, urls, pageMessages }: Props) {
    const shared = useSharedProps();
    const messages = mergedMessages(shared.messages, pageMessages);
    useEventSourceInvalidation(urls.events, ['issue', 'comments']);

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
                    <Form method="post" action={urls.status} className="inline-form">
                        <input type="hidden" name="status" value={issue.status === 'open' ? 'closed' : 'open'} />
                        <button type="submit" className="btn">
                            {text(messages, issue.status === 'open' ? 'IssueClose' : 'IssueReopen')}
                        </button>
                    </Form>
                    <button
                        type="button"
                        className="btn"
                        onClick={() => {
                            void copyMarkdown(urls.markdown);
                        }}
                    >
                        {text(messages, 'CopyMarkdown')}
                    </button>
                    <Form method="post" action={urls.destroy} className="inline-form">
                        <button
                            type="submit"
                            className="btn btn-danger"
                            onClick={(event) => {
                                if (!window.confirm(issue.title)) {
                                    event.preventDefault();
                                }
                            }}
                        >
                            {text(messages, 'BtnDelete')}
                        </button>
                    </Form>
                </div>
            </article>

            <section id="comments" className="comments">
                <h2>
                    {text(messages, 'CommentsHeading')}
                    {comments.length > 0 && <span className="comment-count"> ({comments.length})</span>}
                </h2>

                {comments.length > 0 ? (
                    <ol className="comment-list" role="list">
                        {comments.map((comment) => (
                            <li
                                className={`card comment ${comment.hidden ? 'comment-hidden' : ''}`}
                                id={`comment-${comment.id}`}
                                key={comment.id}
                            >
                                <header className="comment-meta">
                                    <span className="comment-author">
                                        {text(messages, 'Commented', comment.authorName)}
                                    </span>
                                    <a className="comment-permalink" href={`#comment-${comment.id}`}>
                                        <time dateTime={comment.createdAt}>
                                            {formatDateTime(comment.createdAt, shared.locale)}
                                        </time>
                                    </a>
                                    {comment.editedAt && (
                                        <span className="comment-edited">· {text(messages, 'Edited')}</span>
                                    )}
                                </header>
                                {comment.hidden ? (
                                    <>
                                        <p className="comment-hidden-note">
                                            {text(messages, 'MarkedAs', 'comment', comment.hiddenReasonText)}
                                        </p>
                                        <details className="comment-hidden-body">
                                            <summary>{text(messages, 'ShowNoun', 'comment')}</summary>
                                            <div className="comment-body markdown-body">
                                                <IssueMarkdown
                                                    source={comment.body}
                                                    issueURLTemplate={urls.issueUrlTemplate}
                                                />
                                            </div>
                                        </details>
                                    </>
                                ) : (
                                    <div className="comment-body markdown-body">
                                        <IssueMarkdown source={comment.body} issueURLTemplate={urls.issueUrlTemplate} />
                                    </div>
                                )}
                            </li>
                        ))}
                    </ol>
                ) : (
                    <p className="muted">{text(messages, 'CommentsEmpty')}</p>
                )}

                <Form method="post" action={urls.comments} className="comment-form card" resetOnSuccess>
                    {({ errors, processing }) => (
                        <>
                            <div className="field">
                                <label htmlFor="comment-body">{text(messages, 'CommentFormLabel')}</label>
                                <textarea
                                    id="comment-body"
                                    name="body"
                                    rows={4}
                                    required
                                    aria-invalid={Boolean(errors.body)}
                                    aria-describedby="comment-error comment-hint"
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
