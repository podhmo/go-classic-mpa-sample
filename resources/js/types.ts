export type Messages = Record<string, string>;

export type SharedUser = {
    id: number;
    name: string;
};

export type SharedProps = {
    locale: string;
    auth: {
        user: SharedUser | null;
    };
    appUrls: {
        home: string;
        workspaces: string;
        login: string;
        register: string;
        logout: string;
        locale: string;
    };
    csrfToken: string;
    status: string | null;
    notice: string | null;
    noticeId: string | null;
    messages: Messages;
};

export type Workspace = {
    id: number;
    slug: string;
    name: string;
    urls: {
        issues: string;
        issueCreate: string;
        discussions: string;
        labels: string;
    };
};

export type WorkspaceListItem = {
    id: number;
    slug: string;
    name: string;
    description: string;
    issuesCount: number;
    discussionsCount: number;
    urls: {
        issues: string;
        delete: string;
    };
};

export type Label = {
    id: number;
    name: string;
    color: string;
};

export type IssueSummary = {
    id: number;
    title: string;
    status: 'open' | 'closed';
    createdAt: string;
    authorName: string;
    labels: Label[];
    url: string;
};

export type IssueDetail = {
    id: number;
    title: string;
    body: string;
    status: 'open' | 'closed';
    version: number;
    createdAt: string;
    updatedAt: string;
    authorName: string;
    labels: Label[];
};

export type IssueComment = {
    id: number;
    body: string;
    version: number;
    createdAt: string;
    editedAt: string | null;
    authorName: string;
    hidden: boolean;
    hiddenReason: string;
    hiddenReasonText: string;
    urls: {
        update: string;
        destroy: string;
        hide: string;
        unhide: string;
    };
};

export type HideReason = {
    value: string;
    label: string;
};
