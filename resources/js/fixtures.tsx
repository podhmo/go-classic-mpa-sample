import { App as InertiaApp } from '@inertiajs/react';
import { createRoot } from 'react-dom/client';
import { useEffect, useRef, useState, type ReactNode } from 'react';

import '../static/app.css';
import { ConfirmDialog } from './components/ConfirmDialog';
import { IssueMarkdown } from './components/Markdown';
import { MarkdownEditor } from './components/MarkdownEditor';
import './fixtures.css';

const issueURLTemplate = '/w/default/issues/__ID__';

function ConfirmDialogFixture() {
    const dialogRef = useRef<HTMLDialogElement | null>(null);
    return (
        <>
            <button type="button" className="btn btn-danger" onClick={() => dialogRef.current?.showModal()}>
                Open delete dialog
            </button>
            <ConfirmDialog
                action="/fixtures/delete"
                cancelLabel="Cancel"
                confirmLabel="Delete issue"
                description="Delete issue 1?"
                dialogRef={dialogRef}
                idPrefix="fixture-delete-issue"
                title="Delete issue"
                warning="This cannot be undone."
            />
        </>
    );
}

function MarkdownRendererFixture() {
    const source = [
        '**bold** #12 www.example.com',
        'user@example.com',
        '',
        '| state | owner |',
        '|---|---|',
        '| open | devin |',
        '',
        '- [x] hard wrap',
        '- [ ] remaining task',
        '',
        'before <b>inline html</b> after',
        '',
        '> [!WARNING]',
        '> careful',
    ].join('\n');
    return (
        <div className="markdown-body">
            <IssueMarkdown source={source} issueURLTemplate={issueURLTemplate} />
        </div>
    );
}

function MarkdownEditorFixture() {
    return (
        <form className="fixture-editor-form" onSubmit={(event) => event.preventDefault()}>
            <MarkdownEditor
                id="fixture-body"
                rows={7}
                required
                defaultValue={'**draft** #12\n\n> [!TIP]\n> Edit this text; Vite HMR keeps the fixture loop fast.'}
                draftKey="draft:fixture:markdown-editor"
                issueURLTemplate={issueURLTemplate}
                targetLabel="Body"
            />
        </form>
    );
}

type Fixture = {
    description: string;
    id: string;
    render: () => ReactNode;
    title: string;
};

const fixtures: Fixture[] = [
    {
        id: 'markdown-editor',
        title: 'Markdown editor',
        description:
            'Interactive Write/Preview tabs, localStorage draft restore, Ctrl+Enter submit prevention fixture.',
        render: () => <MarkdownEditorFixture />,
    },
    {
        id: 'markdown-renderer',
        title: 'Markdown renderer',
        description:
            'Representative typography, issue references, autolinks, table, task list, raw HTML stripping, and alert icon.',
        render: () => <MarkdownRendererFixture />,
    },
    {
        id: 'confirm-dialog',
        title: 'Confirm dialog',
        description:
            'Native modal destructive confirmation with cancel, backdrop, and keyboard behavior available for manual inspection.',
        render: () => <ConfirmDialogFixture />,
    },
];

function fixtureIDFromHash() {
    return window.location.hash.replace(/^#/, '') || fixtures[0].id;
}

// Keep this entry export-shaped so Vite can self-accept HMR updates in place.
export function FixtureGallery() {
    const [fixtureID, setFixtureID] = useState(fixtureIDFromHash);
    useEffect(() => {
        const onHashChange = () => setFixtureID(fixtureIDFromHash());
        window.addEventListener('hashchange', onHashChange);
        return () => window.removeEventListener('hashchange', onHashChange);
    }, []);

    const fixture = fixtures.find((item) => item.id === fixtureID) ?? fixtures[0];
    return (
        <div className="fixture-shell">
            <nav className="fixture-nav" aria-label="Fixture navigation">
                <h1>Inertia fixtures</h1>
                <ul>
                    {fixtures.map((item) => (
                        <li key={item.id}>
                            <a href={`#${item.id}`} aria-current={item.id === fixture.id ? 'page' : undefined}>
                                {item.title}
                            </a>
                        </li>
                    ))}
                </ul>
            </nav>
            <main className="fixture-main">
                <h2>{fixture.title}</h2>
                <p className="fixture-description">{fixture.description}</p>
                <section className="fixture-stage" aria-label={`${fixture.title} fixture`}>
                    {fixture.render()}
                </section>
            </main>
        </div>
    );
}

const initialPage = {
    component: 'Fixtures',
    flash: {},
    props: {
        errors: {},
        messages: {
            JSWrite: 'Write',
            JSWriteFor: 'Write %[1]s',
            JSPreview: 'Preview',
            JSPreviewFor: 'Preview %[1]s',
            JSPreviewEmpty: 'Nothing to preview.',
        },
    },
    rememberedState: {},
    rescuedProps: [],
    url: '/fixtures',
    version: 'fixture',
};

const root = document.getElementById('root');
if (!root) {
    throw new Error('fixture root element is missing');
}

const reactRoot = import.meta.hot?.data.reactRoot ?? createRoot(root);
if (import.meta.hot) {
    import.meta.hot.data.reactRoot = reactRoot;
    import.meta.hot.accept();
}

reactRoot.render(
    <InertiaApp
        initialPage={initialPage}
        initialComponent={FixtureGallery}
        resolveComponent={() => Promise.resolve(FixtureGallery)}
    />,
);
