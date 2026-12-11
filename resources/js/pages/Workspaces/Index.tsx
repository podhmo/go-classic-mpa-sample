import { Link } from '@inertiajs/react';

import { mergedMessages, text, useEventSourceInvalidation, useSharedProps } from '../../lib/page';
import { AppLayout } from '../../layouts/AppLayout';
import type { Messages, Workspace, WorkspaceListItem } from '../../types';

type Props = {
    workspace?: Workspace;
    workspaces: WorkspaceListItem[];
    urls: {
        index: string;
        create: string;
        events: string;
    };
    pageMessages: Messages;
};

export default function Index({ workspace, workspaces, urls, pageMessages }: Props) {
    const shared = useSharedProps();
    const messages = mergedMessages(shared.messages, pageMessages);
    useEventSourceInvalidation(urls.events, ['workspaces', 'workspace'], undefined, {
        message: text(messages, 'JSUpdated'),
        snapshot: () => workspaces,
    });

    return (
        <AppLayout workspace={workspace}>
            <div className="page-head">
                <h1>{text(messages, 'WorkspacesTitle')}</h1>
                <Link className="btn" href={urls.create}>
                    {text(messages, 'NewWorkspace')}
                </Link>
            </div>

            <div id="workspace-list">
                {workspaces.length > 0 ? (
                    <ul className="workspace-list">
                        {workspaces.map((item) => (
                            <li className="workspace-row" id={`workspace-${item.id}`} key={item.id}>
                                <div className="workspace-main">
                                    <Link className="workspace-slug" href={item.urls.issues}>
                                        w/{item.slug}
                                    </Link>
                                    {item.name !== item.slug && <span className="workspace-name">{item.name}</span>}
                                    {item.description && <p className="workspace-desc">{item.description}</p>}
                                </div>
                                <div className="workspace-meta">
                                    <span>{text(messages, 'WsIssues', item.issuesCount)}</span>
                                    <span>{text(messages, 'WsDiscussions', item.discussionsCount)}</span>
                                    <Link href={item.urls.delete}>{text(messages, 'BtnDelete')}</Link>
                                </div>
                            </li>
                        ))}
                    </ul>
                ) : (
                    <p className="empty-state">{text(messages, 'WsEmpty')}</p>
                )}
            </div>
        </AppLayout>
    );
}
