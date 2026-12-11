import { Form, Link } from '@inertiajs/react';
import type React from 'react';

import { formatDateTime, mergedMessages, text, useEventSourceInvalidation, useSharedProps } from '../../lib/page';
import { AppLayout } from '../../layouts/AppLayout';
import type { IssueSummary, Label, Messages, Workspace } from '../../types';

type Filter = {
    status: string;
    query: string;
    sort: string;
    labelId: number;
    page: number;
    statusExplicit: boolean;
};

type Pagination = {
    page: number;
    totalPages: number;
    total: number;
    rangeStart: number;
    rangeEnd: number;
    prevUrl: string;
    nextUrl: string;
};

type Props = {
    workspace: Workspace;
    issues: IssueSummary[];
    labels: Label[];
    filter: Filter;
    pagination: Pagination;
    urls: {
        index: string;
        create: string;
        events: string;
    };
    pageMessages: Messages;
};

function queryString(base: string, values: Record<string, string | number>): string {
    const params = new URLSearchParams();
    for (const [key, value] of Object.entries(values)) {
        if (value !== '' && value !== 0) {
            params.set(key, String(value));
        }
    }
    const query = params.toString();
    return query ? `${base}?${query}` : base;
}

function statusURL(base: string, filter: Filter, status: string): string {
    return queryString(base, {
        status,
        q: filter.query,
        label: filter.labelId,
        sort: filter.sort,
    });
}

export default function Index({ workspace, issues, labels, filter, pagination, urls, pageMessages }: Props) {
    const shared = useSharedProps();
    const messages = mergedMessages(shared.messages, pageMessages);
    useEventSourceInvalidation(urls.events, ['issues', 'pagination', 'filter', 'labels'], undefined, {
        message: text(messages, 'JSUpdated'),
        snapshot: () => ({ issues, pagination, filter, labels }),
    });

    return (
        <AppLayout workspace={workspace}>
            <div className="page-head">
                <h1>{text(messages, 'IssuesTitle')}</h1>
            </div>

            <nav className="tabs" aria-label={text(messages, 'TabsStatusAria')}>
                {['open', 'closed', 'all'].map((status) => (
                    <Link
                        key={status}
                        className={`tab ${filter.status === status ? 'tab-active' : ''}`}
                        href={statusURL(urls.index, filter, status)}
                        aria-current={filter.status === status ? 'page' : undefined}
                    >
                        {text(messages, `Tab${status[0].toUpperCase()}${status.slice(1)}`)}
                    </Link>
                ))}
            </nav>

            <Form
                method="get"
                action={urls.index}
                className="filter-bar"
                role="search"
                aria-label={text(messages, 'IssuesFilterAria')}
            >
                {filter.statusExplicit && <input type="hidden" name="status" value={filter.status} />}
                <div className="filter-field">
                    <label htmlFor="filter-q">{text(messages, 'FilterSearch')}</label>
                    <input
                        type="search"
                        id="filter-q"
                        name="q"
                        defaultValue={filter.query}
                        placeholder={text(messages, 'FilterSearchPh')}
                    />
                </div>
                <div className="filter-field">
                    <label htmlFor="filter-label">{text(messages, 'IssuesFilterLabel')}</label>
                    <select id="filter-label" name="label" defaultValue={filter.labelId || ''}>
                        <option value="">{text(messages, 'IssuesFilterAllLabels')}</option>
                        {labels.map((label) => (
                            <option key={label.id} value={label.id}>
                                {label.name}
                            </option>
                        ))}
                    </select>
                </div>
                <div className="filter-field">
                    <label htmlFor="filter-sort">{text(messages, 'FilterSort')}</label>
                    <select id="filter-sort" name="sort" defaultValue={filter.sort === 'oldest' ? 'oldest' : 'newest'}>
                        <option value="newest">{text(messages, 'SortNewest')}</option>
                        <option value="oldest">{text(messages, 'SortOldest')}</option>
                    </select>
                </div>
                <div className="filter-actions">
                    <button type="submit" className="btn">
                        {text(messages, 'FilterApply')}
                    </button>
                    {(filter.query || filter.labelId !== 0 || filter.status !== 'open' || filter.sort) && (
                        <Link className="btn btn-quiet" href={urls.index}>
                            {text(messages, 'FilterClear')}
                        </Link>
                    )}
                </div>
            </Form>

            <div>
                {issues.length > 0 ? (
                    <>
                        <p className="result-count">
                            {text(
                                messages,
                                'IssuesCount',
                                pagination.rangeStart,
                                pagination.rangeEnd,
                                pagination.total,
                            )}
                        </p>
                        <ul className="issue-list" role="list">
                            {issues.map((issue) => (
                                <li className="issue-row" key={issue.id}>
                                    <div className="issue-row-main">
                                        <Link className="issue-title" href={issue.url}>
                                            {issue.title}
                                        </Link>
                                        <span className="issue-num">#{issue.id}</span>
                                    </div>
                                    <div className="issue-row-meta">
                                        <span className={`badge badge-${issue.status}`}>
                                            {text(messages, issue.status === 'open' ? 'StatusOpen' : 'StatusClosed')}
                                        </span>
                                        {issue.labels.map((label) => (
                                            <Link
                                                key={label.id}
                                                className="label-badge"
                                                style={{ '--label-color': label.color } as React.CSSProperties}
                                                href={queryString(urls.index, { status: 'all', label: label.id })}
                                            >
                                                {label.name}
                                            </Link>
                                        ))}
                                        <time className="issue-time" dateTime={issue.createdAt}>
                                            {text(messages, 'OpenedAt', formatDateTime(issue.createdAt, shared.locale))}
                                        </time>
                                    </div>
                                </li>
                            ))}
                        </ul>
                        {pagination.totalPages > 1 && (
                            <nav className="pagination" aria-label={text(messages, 'PagerAria')}>
                                {pagination.prevUrl ? (
                                    <Link className="btn" href={pagination.prevUrl}>
                                        {text(messages, 'PagerPrev')}
                                    </Link>
                                ) : (
                                    <span className="btn btn-disabled" aria-disabled="true">
                                        {text(messages, 'PagerPrev')}
                                    </span>
                                )}
                                <span className="page-info">
                                    {text(messages, 'PagerInfo', pagination.page, pagination.totalPages)}
                                </span>
                                {pagination.nextUrl ? (
                                    <Link className="btn" href={pagination.nextUrl}>
                                        {text(messages, 'PagerNext')}
                                    </Link>
                                ) : (
                                    <span className="btn btn-disabled" aria-disabled="true">
                                        {text(messages, 'PagerNext')}
                                    </span>
                                )}
                            </nav>
                        )}
                    </>
                ) : (
                    <div className="empty-state">
                        {filter.query || filter.labelId !== 0 || filter.status !== 'open' || filter.sort ? (
                            <>
                                <p className="empty-lead">{text(messages, 'IssuesEmptyFiltered')}</p>
                                <p>
                                    {text(messages, 'EmptyTryPre')}{' '}
                                    <Link href={urls.index}>{text(messages, 'EmptyClearLink')}</Link>
                                    {text(messages, 'EmptyTryTail')}
                                </p>
                            </>
                        ) : (
                            <>
                                <p className="empty-lead">{text(messages, 'IssuesEmptyNone')}</p>
                                <p>
                                    <Link className="btn btn-primary" href={urls.create}>
                                        {text(messages, 'IssuesEmptyCreate')}
                                    </Link>
                                </p>
                            </>
                        )}
                    </div>
                )}
            </div>
        </AppLayout>
    );
}
