import { Link } from '@inertiajs/react';
import type { ReactNode } from 'react';
import { useEffect, useRef } from 'react';

import { clearPostedDraft } from '../lib/draft';
import { toast } from '../lib/toast';
import { text, useSharedProps } from '../lib/page';
import type { Workspace } from '../types';

export function AppLayout({ children, workspace }: { children: ReactNode; workspace?: Workspace }) {
    const shared = useSharedProps();
    useEffect(() => {
        clearPostedDraft();
    });
    const toastedNoticeRef = useRef<string | null | undefined>(undefined);
    useEffect(() => {
        if (!shared.notice || shared.noticeId == null || toastedNoticeRef.current === shared.noticeId) return;
        toastedNoticeRef.current = shared.noticeId;
        toast(shared.notice, {
            closeLabel: text(shared.messages, 'JSToastClose'),
            regionLabel: text(shared.messages, 'JSToastNotifications'),
        });
    });
    const messages = shared.messages;
    const currentPath = window.location.pathname + window.location.search;
    const loginURL = `${shared.appUrls.login}?next=${encodeURIComponent(currentPath)}`;
    const registerURL = `${shared.appUrls.register}?next=${encodeURIComponent(currentPath)}`;
    const localeURL = `${shared.appUrls.locale}?lang=${shared.locale === 'en' ? 'ja' : 'en'}`;

    return (
        <>
            <a className="skip-link" href="#main-content">
                {text(messages, 'LayoutSkip')}
            </a>
            <header className="site-header">
                <div className="header-bar">
                    <div className="container header-inner">
                        <a className="site-title" href={workspace ? workspace.urls.issues : shared.appUrls.home}>
                            Zatudan
                        </a>
                        <nav className="site-nav" aria-label={text(messages, 'LayoutNavMain')}>
                            {workspace && (
                                <>
                                    <Link href={workspace.urls.issues} aria-current="page">
                                        {text(messages, 'LayoutNavIssues')}
                                    </Link>
                                    <a href={workspace.urls.discussions}>{text(messages, 'LayoutNavDiscussions')}</a>
                                    <a href={workspace.urls.labels}>{text(messages, 'LayoutNavLabels')}</a>
                                </>
                            )}
                            <Link href={shared.appUrls.workspaces}>{text(messages, 'LayoutNavWorkspaces')}</Link>
                            {workspace && (
                                <Link className="btn" href={workspace.urls.issueCreate}>
                                    {text(messages, 'LayoutNavNewIssue')}
                                </Link>
                            )}
                            {shared.auth.user ? (
                                <>
                                    <span className="user-handle">@{shared.auth.user.name}</span>
                                    <form method="post" action={shared.appUrls.logout} className="inline-form">
                                        <input type="hidden" name="_token" value={shared.csrfToken} />
                                        <button type="submit" className="btn btn-quiet">
                                            {text(messages, 'LayoutNavLogout')}
                                        </button>
                                    </form>
                                </>
                            ) : (
                                <>
                                    <Link href={loginURL}>{text(messages, 'LayoutNavLogin')}</Link>
                                    <Link href={registerURL}>{text(messages, 'LayoutNavRegister')}</Link>
                                </>
                            )}
                            <a
                                href={localeURL}
                                hrefLang={shared.locale === 'en' ? 'ja' : 'en'}
                                lang={shared.locale === 'en' ? 'ja' : 'en'}
                            >
                                {shared.locale === 'en' ? '日本語' : 'English'}
                            </a>
                        </nav>
                    </div>
                </div>
            </header>
            <main className="container main-content" id="main-content" tabIndex={-1}>
                {shared.status && (
                    <p className="field-error" role="alert">
                        {shared.status}
                    </p>
                )}
                {children}
            </main>
            <footer className="site-footer">
                <div className="container">
                    <p>{text(messages, 'LayoutFooter')}</p>
                </div>
            </footer>
        </>
    );
}
