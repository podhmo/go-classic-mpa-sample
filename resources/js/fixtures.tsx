import { App as InertiaApp, Form, router } from '@inertiajs/react';
import { createRoot } from 'react-dom/client';
import { useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react';

import '../static/app.css';
import { ConfirmDialog } from './components/ConfirmDialog';
import { IssueMarkdown } from './components/Markdown';
import { MarkdownEditor } from './components/MarkdownEditor';
import './fixtures.css';

const issueURLTemplate = '/w/default/issues/__ID__';

function ConfirmDialogFixture({ warning = true }: { warning?: boolean }) {
    const dialogRef = useRef<HTMLDialogElement | null>(null);
    const suffix = warning ? 'warning' : 'plain';
    return (
        <>
            <button type="button" className="btn btn-danger" onClick={() => dialogRef.current?.showModal()}>
                Open delete dialog
            </button>
            <ConfirmDialog
                action={`/fixtures.html?fixture-delete=1#confirm-dialog/${suffix}`}
                cancelLabel="Cancel"
                confirmLabel="Delete issue"
                description="Delete issue 1?"
                dialogRef={dialogRef}
                idPrefix={`fixture-delete-issue-${suffix}`}
                title="Delete issue"
                warning={warning ? 'This cannot be undone.' : undefined}
            />
        </>
    );
}

const rendererSource = [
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

const alertMatrixSource = [
    '> [!NOTE]',
    '> note body',
    '',
    '> [!TIP]',
    '> tip body',
    '',
    '> [!IMPORTANT]',
    '> important body',
    '',
    '> [!WARNING]',
    '> warning body',
    '',
    '> [!CAUTION]',
    '> caution body',
].join('\n');

const hardWrapSource = [
    'single line break',
    'becomes a rendered break',
    '',
    'A very long paragraph keeps wrapping naturally at the fixture width rather than relying on a server-rendered page. It includes #12 and www.example.com so wrapping can be checked beside rendered inline markup.',
].join('\n');

function MarkdownRendererFixture({ source }: { source: string }) {
    return (
        <div className="markdown-body">
            <IssueMarkdown source={source} issueURLTemplate={issueURLTemplate} />
        </div>
    );
}

function MarkdownEditorFixture({
    defaultValue,
    draftKey,
    invalid = false,
    pending = false,
    rows = 7,
    targetLabel = 'Body',
}: {
    defaultValue: string;
    draftKey?: string;
    invalid?: boolean;
    pending?: boolean;
    rows?: number;
    targetLabel?: string;
}) {
    const errorID = 'fixture-body-error';
    const hintID = 'fixture-body-hint';
    return (
        <form className="fixture-editor-form" onSubmit={(event) => event.preventDefault()}>
            <div className="field">
                <label htmlFor="fixture-body">{targetLabel}</label>
                <MarkdownEditor
                    id="fixture-body"
                    rows={rows}
                    required
                    defaultValue={defaultValue}
                    draftKey={draftKey}
                    issueURLTemplate={issueURLTemplate}
                    targetLabel={targetLabel}
                    ariaInvalid={invalid}
                    ariaDescribedby={invalid ? `${errorID} ${hintID}` : hintID}
                />
                {invalid && (
                    <p className="field-error" id={errorID}>
                        {targetLabel} is required.
                    </p>
                )}
                <p className="field-hint" id={hintID}>
                    Markdown is supported. Single line breaks become line breaks.
                </p>
            </div>
            <div className="form-actions">
                <button type="submit" className="btn btn-primary" disabled={pending}>
                    Save
                </button>
            </div>
        </form>
    );
}

function InertiaProcessingFixture({
    outcome,
    asyncVisits = false,
    delay,
}: {
    outcome: 'success' | 'error';
    asyncVisits?: boolean;
    delay?: number;
}) {
    const errorID = `fixture-processing-${outcome}-error`;
    const hintID = `fixture-processing-${outcome}-hint`;
    return (
        <Form
            method="post"
            action={`/fixtures-inertia?outcome=${outcome}${delay ? `&delay=${delay}` : ''}`}
            className="fixture-editor-form"
            options={{ preserveUrl: true, async: asyncVisits }}
            resetOnSuccess
        >
            {({ errors, processing, recentlySuccessful }) => (
                <>
                    <div className="field">
                        <label htmlFor={`fixture-processing-${outcome}-body`}>Body</label>
                        <MarkdownEditor
                            id={`fixture-processing-${outcome}-body`}
                            rows={6}
                            required
                            defaultValue={'Live processing body\n\nSubmit this and watch the button state.'}
                            draftKey={`draft:fixture:processing:${outcome}`}
                            issueURLTemplate={issueURLTemplate}
                            targetLabel="Body"
                            ariaInvalid={Boolean(errors.body)}
                            ariaDescribedby={errors.body ? `${errorID} ${hintID}` : hintID}
                        />
                        {errors.body && (
                            <p className="field-error" id={errorID}>
                                {String(errors.body)}
                            </p>
                        )}
                        <p className="field-hint" id={hintID}>
                            The dev-only Vite endpoint delays this response intentionally.
                        </p>
                    </div>
                    <div className="form-actions">
                        <button type="submit" className="btn btn-primary" disabled={processing}>
                            {processing ? 'Saving…' : 'Save'}
                        </button>
                        {recentlySuccessful && <p role="status">Saved.</p>}
                    </div>
                </>
            )}
        </Form>
    );
}

function InertiaCancellableFormFixture() {
    const cancelToken = useRef<{ cancel: () => void } | null>(null);
    return (
        <Form
            method="post"
            action="/fixtures-inertia?outcome=success&delay=1500"
            className="fixture-editor-form"
            options={{ preserveUrl: true, async: true }}
            resetOnSuccess
            onCancelToken={(token) => {
                cancelToken.current = token;
            }}
        >
            {({ processing }) => (
                <>
                    <div className="field">
                        <label htmlFor="fixture-processing-cancel-body">Body</label>
                        <MarkdownEditor
                            id="fixture-processing-cancel-body"
                            rows={6}
                            required
                            defaultValue={
                                'Cancellable form body\n\nSubmit this and cancel before the delayed response.'
                            }
                            draftKey="draft:fixture:processing:cancel-form"
                            issueURLTemplate={issueURLTemplate}
                            targetLabel="Body"
                        />
                        <p className="field-hint">
                            The cancel button uses the cancel token exposed by this form submission.
                        </p>
                    </div>
                    <div className="form-actions">
                        <button type="button" className="btn" onClick={() => cancelToken.current?.cancel()}>
                            Cancel form visit
                        </button>
                        <button type="submit" className="btn btn-primary" disabled={processing}>
                            {processing ? 'Saving…' : 'Start slow save'}
                        </button>
                    </div>
                </>
            )}
        </Form>
    );
}

function InertiaProgrammaticVisitFixture() {
    const cancelToken = useRef<{ cancel: () => void } | null>(null);
    const submit = (outcome: 'success' | 'error' | 'network-error' | 'http-exception', delay: number) => {
        router.post(`/fixtures-inertia?outcome=${outcome}&delay=${delay}`, {}, { async: true, preserveUrl: true });
    };
    const startCancellableVisit = () => {
        router.post(
            '/fixtures-inertia?outcome=success&delay=1500',
            {},
            {
                async: true,
                preserveUrl: true,
                onCancelToken: (token) => {
                    cancelToken.current = token;
                },
            },
        );
    };
    return (
        <>
            <p className="fixture-description">
                These buttons call <code>router.post</code> directly, so no DOM submit capture records the initiating
                component. The action log can only reconstruct an unattributed visit from the Inertia before event.
            </p>
            <div className="form-actions fixture-programmatic-actions">
                <button type="button" className="btn btn-primary" onClick={() => submit('success', 1200)}>
                    Slow success visit
                </button>
                <button type="button" className="btn" onClick={() => submit('error', 300)}>
                    Fast error visit
                </button>
                <button type="button" className="btn" onClick={() => submit('network-error', 250)}>
                    Network failure visit
                </button>
                <button type="button" className="btn" onClick={() => submit('http-exception', 100)}>
                    HTTP 500 visit
                </button>
                <button type="button" className="btn" onClick={startCancellableVisit}>
                    Cancellable slow visit
                </button>
                <button type="button" className="btn" onClick={() => cancelToken.current?.cancel()}>
                    Cancel active visit
                </button>
            </div>
        </>
    );
}

type FixtureControlValue = boolean | number | string;
type FixtureControlValues = Record<string, FixtureControlValue>;

type FixtureControlBase = {
    id: string;
    title: string;
};

type FixtureTextControl = FixtureControlBase & {
    defaultValue: string;
    rows?: number;
    type?: 'text';
};

type FixtureBooleanControl = FixtureControlBase & {
    defaultValue: boolean;
    type: 'boolean';
};

type FixtureNumberControl = FixtureControlBase & {
    defaultValue: number;
    max?: number;
    min?: number;
    step?: number;
    type: 'number';
};

type FixtureSelectControl = FixtureControlBase & {
    defaultValue: string;
    options: { label: string; value: string }[];
    type: 'select';
};

type FixtureControl = FixtureTextControl | FixtureBooleanControl | FixtureNumberControl | FixtureSelectControl;

function stringControlValue(value: FixtureControlValue | undefined, fallback = '') {
    return typeof value === 'string' ? value : fallback;
}

function numberControlValue(value: FixtureControlValue | undefined, fallback: number) {
    return typeof value === 'number' ? value : fallback;
}

function numberInputControlValue(value: FixtureControlValue | undefined, fallback: number) {
    return typeof value === 'number' || typeof value === 'string' ? value : fallback;
}

type FixtureVariant = {
    controls?: FixtureControl[];
    description?: string;
    id: string;
    render: (values: FixtureControlValues) => ReactNode;
    title: string;
};

type Fixture = {
    description: string;
    id: string;
    title: string;
    variants: FixtureVariant[];
};

const fixtures: Fixture[] = [
    {
        id: 'markdown-editor',
        title: 'Markdown editor',
        description: 'Interactive Write/Preview tabs, localStorage draft restore, and form state variants.',
        variants: [
            {
                id: 'default',
                title: 'Default draft',
                description: 'Type, switch Write/Preview, reload, and confirm localStorage draft restore.',
                render: () => (
                    <MarkdownEditorFixture
                        defaultValue={
                            '**draft** #12\n\n> [!TIP]\n> Edit this text; Vite HMR keeps the fixture loop fast.'
                        }
                        draftKey="draft:fixture:markdown-editor"
                    />
                ),
            },
            {
                id: 'validation-error',
                title: 'Validation error',
                description: 'Server-error markup shape: aria-invalid, describedby, error text, and hint together.',
                render: () => <MarkdownEditorFixture defaultValue="" invalid />,
            },
            {
                id: 'pending-static',
                title: 'Pending static',
                description:
                    'Visual approximation of Inertia processing: only the submit button disabled state is fixed here.',
                render: () => (
                    <MarkdownEditorFixture defaultValue={'A body submitted while processing is pending.'} pending />
                ),
            },
            {
                id: 'empty',
                title: 'Empty preview',
                description: 'Start empty, then open Preview manually to inspect the localized empty placeholder.',
                render: () => <MarkdownEditorFixture defaultValue="" />,
            },
            {
                id: 'typed-props',
                title: 'Typed props controls',
                description: 'Boolean, select, and number controls update editor props without editing fixture source.',
                controls: [
                    {
                        type: 'boolean',
                        id: 'invalid',
                        title: 'Show validation error',
                        defaultValue: false,
                    },
                    {
                        type: 'boolean',
                        id: 'pending',
                        title: 'Pending submit button',
                        defaultValue: false,
                    },
                    {
                        type: 'number',
                        id: 'rows',
                        title: 'Editor rows',
                        defaultValue: 7,
                        min: 3,
                        max: 16,
                    },
                    {
                        type: 'select',
                        id: 'targetLabel',
                        title: 'Editor target label',
                        defaultValue: 'Body',
                        options: [
                            { value: 'Body', label: 'Body' },
                            { value: 'Comment', label: 'Comment' },
                        ],
                    },
                ],
                render: (values) => (
                    <MarkdownEditorFixture
                        defaultValue={'**typed** controls\n\nToggle props below without editing fixture source.'}
                        invalid={values.invalid === true}
                        pending={values.pending === true}
                        rows={numberControlValue(values.rows, 7)}
                        targetLabel={values.targetLabel === 'Comment' ? 'Comment' : 'Body'}
                    />
                ),
            },
        ],
    },
    {
        id: 'inertia-processing',
        title: 'Inertia processing',
        description: 'Live Inertia form submissions against a delayed dev-only endpoint.',
        variants: [
            {
                id: 'success',
                title: 'Delayed success',
                description:
                    'Submit once: processing disables the button, success resets the editor, and Saved appears.',
                render: () => <InertiaProcessingFixture outcome="success" />,
            },
            {
                id: 'validation-error',
                title: 'Delayed validation error',
                description:
                    'Submit once: processing is visible, then the response preserves input and shows a field error.',
                render: () => <InertiaProcessingFixture outcome="error" />,
            },
            {
                id: 'overlapping-async',
                title: 'Overlapping async results',
                description:
                    'Submit the slow success form and then the faster error form: document-level Inertia events keep each result attached to its own submit.',
                render: () => (
                    <>
                        <InertiaProcessingFixture outcome="success" asyncVisits delay={1200} />
                        <InertiaProcessingFixture outcome="error" asyncVisits delay={300} />
                    </>
                ),
            },
            {
                id: 'interrupted-sync',
                title: 'Interrupted sync submit',
                description:
                    'Submit the slow success form and then the faster error form without async visits: the second visit interrupts the first.',
                render: () => (
                    <>
                        <InertiaProcessingFixture outcome="success" delay={1200} />
                        <InertiaProcessingFixture outcome="error" delay={300} />
                    </>
                ),
            },
            {
                id: 'cancel-form',
                title: 'Cancelled form submit',
                description:
                    'Submit the slow form and cancel it before the delayed response: the outcome correlates to the real fixture form submit.',
                render: () => <InertiaCancellableFormFixture />,
            },
            {
                id: 'programmatic-overlap',
                title: 'Programmatic overlapping visits',
                description:
                    'Call success, validation-error, network-failure, and HTTP-500 router.post visits directly: results correlate by visit id or current-core event ordering, but the initiating button remains unattributed.',
                render: () => <InertiaProgrammaticVisitFixture />,
            },
        ],
    },
    {
        id: 'markdown-renderer',
        title: 'Markdown renderer',
        description: 'Representative typography and state matrices for the shared client markdown renderer.',
        variants: [
            {
                id: 'representative',
                title: 'Representative corpus',
                description:
                    'Issue references, autolinks, table, task list, raw HTML stripping, and one warning alert.',
                render: () => <MarkdownRendererFixture source={rendererSource} />,
            },
            {
                id: 'free-form',
                title: 'Free-form source',
                description: 'Edit the markdown source control and inspect the renderer output immediately.',
                controls: [
                    {
                        id: 'source',
                        title: 'Markdown source',
                        defaultValue: rendererSource,
                        rows: 10,
                    },
                ],
                render: (values) => <MarkdownRendererFixture source={stringControlValue(values.source)} />,
            },
            {
                id: 'alert-matrix',
                title: 'Alert matrix',
                description: 'All goldmark-alert-compatible callout kinds and their SVG icons.',
                render: () => <MarkdownRendererFixture source={alertMatrixSource} />,
            },
            {
                id: 'hard-wrap',
                title: 'Hard wrap and long text',
                description: 'Manual line breaks plus a long paragraph for natural wrapping checks.',
                render: () => <MarkdownRendererFixture source={hardWrapSource} />,
            },
        ],
    },
    {
        id: 'confirm-dialog',
        title: 'Confirm dialog',
        description: 'Native modal destructive confirmation variants.',
        variants: [
            {
                id: 'warning',
                title: 'Destructive warning',
                description: 'Canonical destructive copy with warning text included in aria-describedby.',
                render: () => <ConfirmDialogFixture />,
            },
            {
                id: 'plain',
                title: 'Without warning',
                description: 'Optional warning omitted; useful for checking spacing and accessible description wiring.',
                render: () => <ConfirmDialogFixture warning={false} />,
            },
        ],
    },
];

type FixtureLocation = {
    controlQuery: string;
    fixtureID: string;
    variantID: string;
};

function fixtureLocationFromHash(): FixtureLocation {
    const [path = '', controlQuery = ''] = window.location.hash.replace(/^#/, '').split('?');
    const [fixtureID, variantID] = path.split('/');
    return { controlQuery, fixtureID: fixtureID || 'index', variantID: variantID || '' };
}

function parseControlValues(query: string, controls: FixtureControl[] | undefined): FixtureControlValues {
    const values: FixtureControlValues = {};
    if (!controls) return values;
    const params = new URLSearchParams(query);
    for (const control of controls) {
        const raw = params.get(control.id);
        if (raw === null) continue;
        if (control.type === 'boolean') {
            if (raw === 'true' || raw === 'false') values[control.id] = raw === 'true';
            continue;
        }
        if (control.type === 'number') {
            if (raw === '') {
                values[control.id] = '';
                continue;
            }
            const value = Number(raw);
            if (Number.isFinite(value)) values[control.id] = value;
            continue;
        }
        if (control.type === 'select' && !control.options.some((option) => option.value === raw)) continue;
        values[control.id] = raw;
    }
    return values;
}

function controlValuesFromLocation(location: FixtureLocation) {
    const fixture = fixtures.find((item) => item.id === location.fixtureID);
    if (!fixture) return null;
    const variant = fixture.variants.find((item) => item.id === location.variantID) ?? fixture.variants[0];
    return {
        key: `${fixture.id}:${variant.id}`,
        values: parseControlValues(location.controlQuery, variant.controls),
    };
}

function controlValuesWithDefaults(
    controls: FixtureControl[] | undefined,
    storedValues: FixtureControlValues | undefined,
) {
    const values: FixtureControlValues = {};
    for (const control of controls ?? []) {
        values[control.id] = control.defaultValue;
    }
    return { ...values, ...storedValues };
}

function controlValueIsDefault(control: FixtureControl, value: FixtureControlValue | undefined) {
    return (value ?? control.defaultValue) === control.defaultValue;
}

function hasControlOverrides(values: FixtureControlValues, controls: FixtureControl[] | undefined) {
    return Boolean(controls?.some((control) => !controlValueIsDefault(control, values[control.id])));
}

function fixtureHash(
    fixtureID: string,
    variantID: string,
    controls: FixtureControl[] | undefined,
    values: FixtureControlValues,
) {
    const params = new URLSearchParams();
    for (const control of controls ?? []) {
        const value = values[control.id] ?? control.defaultValue;
        if (controlValueIsDefault(control, value)) continue;
        if (control.type === 'select' && !control.options.some((option) => option.value === value)) continue;
        params.set(control.id, String(value));
    }
    const query = params.toString();
    return `#${fixtureID}/${variantID}${query ? `?${query}` : ''}`;
}

function indexQueryFromLocation(location: FixtureLocation) {
    if (location.fixtureID !== 'index') return '';
    return new URLSearchParams(location.controlQuery).get('q') ?? '';
}

function indexHash(query: string) {
    const params = new URLSearchParams();
    if (query) params.set('q', query);
    const queryString = params.toString();
    return `#index${queryString ? `?${queryString}` : ''}`;
}

function indexFilterText(...parts: (string | undefined)[]) {
    return parts.filter(Boolean).join(' ').toLowerCase();
}

function FixtureIndex({
    hrefFor,
    query,
    onQueryChange,
}: {
    hrefFor: (fixtureID: string, variantID?: string) => string;
    query: string;
    onQueryChange: (query: string) => void;
}) {
    const normalizedQuery = query.trim().toLowerCase();
    const filteredFixtures = fixtures
        .map((fixture) => {
            const fixtureMatches = indexFilterText(fixture.title, fixture.description).includes(normalizedQuery);
            const variants = fixture.variants.filter(
                (variant) =>
                    !normalizedQuery ||
                    fixtureMatches ||
                    indexFilterText(variant.title, variant.description).includes(normalizedQuery),
            );
            return { fixture, fixtureMatches, variants };
        })
        .filter((entry) => !normalizedQuery || entry.fixtureMatches || entry.variants.length);
    const variantCount = filteredFixtures.reduce((count, entry) => count + entry.variants.length, 0);
    return (
        <>
            <h1>Fixture index</h1>
            <p className="fixture-description">
                Deep links to every component fixture variant. These are component-level fixtures, not full app page
                fixtures.
            </p>
            <search className="fixture-index-filter">
                <label htmlFor="fixture-index-filter-input">Filter fixtures</label>
                <input
                    id="fixture-index-filter-input"
                    name="filter"
                    type="search"
                    value={query}
                    autoComplete="off"
                    autoCorrect="off"
                    autoCapitalize="none"
                    spellCheck={false}
                    aria-describedby="fixture-index-filter-count"
                    onChange={(event) => onQueryChange(event.target.value)}
                />
                <p id="fixture-index-filter-count">
                    {normalizedQuery
                        ? `${variantCount} matching ${variantCount === 1 ? 'variant' : 'variants'}`
                        : 'Showing all variants'}
                </p>
            </search>
            {filteredFixtures.length ? (
                <div className="fixture-index">
                    {filteredFixtures.map(({ fixture, variants }) => (
                        <section className="fixture-index-group" key={fixture.id}>
                            <h2>
                                <a href={hrefFor(fixture.id)}>{fixture.title}</a>
                            </h2>
                            <p>{fixture.description}</p>
                            <ul>
                                {variants.map((variant) => (
                                    <li key={variant.id}>
                                        <a
                                            href={hrefFor(fixture.id, variant.id)}
                                            aria-label={`${variant.title} in ${fixture.title}`}
                                        >
                                            {variant.title}
                                        </a>
                                        {variant.description && <span> — {variant.description}</span>}
                                    </li>
                                ))}
                            </ul>
                        </section>
                    ))}
                </div>
            ) : (
                <p className="fixture-description">No fixture variants match this filter.</p>
            )}
        </>
    );
}

type FixtureAction = {
    id: number;
    label: string;
    submitID?: number;
};

type PendingFixtureSubmit = {
    fixtureTitle: string;
    id: number;
    variantTitle: string;
};

// Keep this entry export-shaped so Vite can self-accept HMR updates in place.
export function FixtureGallery() {
    const [location, setLocation] = useState(fixtureLocationFromHash);
    const [actions, setActions] = useState<FixtureAction[]>([]);
    const [indexQuery, setIndexQuery] = useState(() => indexQueryFromLocation(fixtureLocationFromHash()));
    const [controlValues, setControlValues] = useState<Record<string, FixtureControlValues>>(() => {
        const shared = controlValuesFromLocation(fixtureLocationFromHash());
        return shared ? { [shared.key]: shared.values } : {};
    });
    const nextActionID = useRef(1);
    const pendingSubmit = useRef<PendingFixtureSubmit | null>(null);
    const pendingFailureKinds = useRef<string[]>([]);
    const submitByVisitID = useRef(new Map<string, PendingFixtureSubmit>());
    useEffect(() => {
        const onHashChange = () => {
            const nextLocation = fixtureLocationFromHash();
            setLocation(nextLocation);
            setIndexQuery(indexQueryFromLocation(nextLocation));
            const shared = controlValuesFromLocation(nextLocation);
            if (shared) {
                setControlValues((current) => ({ ...current, [shared.key]: shared.values }));
            }
        };
        window.addEventListener('hashchange', onHashChange);
        return () => window.removeEventListener('hashchange', onHashChange);
    }, []);

    useEffect(() => {
        const detailOf = (event: Event) =>
            (
                event as CustomEvent<{
                    errors?: Record<string, string>;
                    visit?: { cancelled?: boolean; id?: string; interrupted?: boolean; method?: string; url?: URL };
                    visitId?: string;
                }>
            ).detail;
        const appendResult = (result: string, submit: PendingFixtureSubmit) => {
            const id = nextActionID.current++;
            setActions((current) =>
                [
                    { id, label: `${result} in ${submit.fixtureTitle} / ${submit.variantTitle}`, submitID: submit.id },
                    ...current,
                ].slice(0, 8),
            );
        };
        const onBefore = (event: Event) => {
            const visit = detailOf(event)?.visit;
            const visitID = visit?.id;
            if (!visitID) return;
            let submit = pendingSubmit.current;
            if (submit) {
                pendingSubmit.current = null;
            } else {
                const id = nextActionID.current++;
                const method = (visit.method ?? 'get').toUpperCase();
                const url = visit.url ? `${visit.url.pathname}${visit.url.search}${visit.url.hash}` : '';
                submit = { fixtureTitle: 'Programmatic visit', id, variantTitle: 'unattributed callback' };
                setActions((current) =>
                    [
                        {
                            id,
                            label: `programmatic ${method} ${url} in Programmatic visit / unattributed callback`,
                        },
                        ...current,
                    ].slice(0, 8),
                );
            }
            submitByVisitID.current.set(visitID, submit);
        };
        const onSuccess = (event: Event) => {
            const visitID = detailOf(event)?.visitId;
            const submit = visitID ? submitByVisitID.current.get(visitID) : undefined;
            if (!visitID || !submit) return;
            submitByVisitID.current.delete(visitID);
            appendResult('inertia success event', submit);
        };
        const onError = (event: Event) => {
            const detail = detailOf(event);
            const visitID = detail?.visitId;
            const submit = visitID ? submitByVisitID.current.get(visitID) : undefined;
            if (!visitID || !submit) return;
            submitByVisitID.current.delete(visitID);
            const fields = Object.keys(detail?.errors ?? {}).join(', ');
            appendResult(`inertia error event${fields ? ` (${fields})` : ''}`, submit);
        };
        const onNetworkError = (event: Event) => {
            event.preventDefault();
            pendingFailureKinds.current.push('networkError');
        };
        const onHttpException = (event: Event) => {
            event.preventDefault();
            pendingFailureKinds.current.push('httpException');
        };
        const onFinish = (event: Event) => {
            const visit = detailOf(event)?.visit;
            const visitID = visit?.id;
            const failureKind = pendingFailureKinds.current.shift();
            const submit = visitID ? submitByVisitID.current.get(visitID) : undefined;
            if (visitID && submit) {
                if (failureKind) appendResult(`inertia ${failureKind} event`, submit);
                if (visit?.interrupted) appendResult('inertia interrupted event', submit);
                if (visit?.cancelled) appendResult('inertia cancelled event', submit);
                submitByVisitID.current.delete(visitID);
            }
        };
        document.addEventListener('inertia:before', onBefore);
        document.addEventListener('inertia:success', onSuccess);
        document.addEventListener('inertia:error', onError);
        document.addEventListener('inertia:networkError', onNetworkError);
        document.addEventListener('inertia:httpException', onHttpException);
        document.addEventListener('inertia:finish', onFinish);
        return () => {
            document.removeEventListener('inertia:before', onBefore);
            document.removeEventListener('inertia:success', onSuccess);
            document.removeEventListener('inertia:error', onError);
            document.removeEventListener('inertia:networkError', onNetworkError);
            document.removeEventListener('inertia:httpException', onHttpException);
            document.removeEventListener('inertia:finish', onFinish);
        };
    }, []);

    const matchedFixture = fixtures.find((item) => item.id === location.fixtureID);
    const showingIndex = location.fixtureID === 'index' || !matchedFixture;
    const fixture = matchedFixture ?? fixtures[0];
    const variant = fixture.variants.find((item) => item.id === location.variantID) ?? fixture.variants[0];
    const variantKey = `${fixture.id}:${variant.id}`;
    const values = controlValuesWithDefaults(variant.controls, controlValues[variantKey]);
    const setControlValue = (id: string, value: FixtureControlValue) => {
        setControlValues((current) => ({
            ...current,
            [variantKey]: { ...current[variantKey], [id]: value },
        }));
    };
    const controlsHaveOverrides = hasControlOverrides(values, variant.controls);
    const resetControls = () => {
        setControlValues((current) => ({ ...current, [variantKey]: {} }));
    };
    const shareHash = fixtureHash(fixture.id, variant.id, variant.controls, values);
    const fixtureHref = (fixtureID: string, variantID = '') => {
        const targetFixture = fixtures.find((item) => item.id === fixtureID);
        if (!targetFixture) return '#index';
        const targetVariant = targetFixture.variants.find((item) => item.id === variantID) ?? targetFixture.variants[0];
        const targetKey = `${targetFixture.id}:${targetVariant.id}`;
        return fixtureHash(
            targetFixture.id,
            targetVariant.id,
            targetVariant.controls,
            controlValuesWithDefaults(targetVariant.controls, controlValues[targetKey]),
        );
    };
    useEffect(() => {
        if (showingIndex || window.location.hash === shareHash) return;
        window.history.replaceState(null, '', `${window.location.pathname}${window.location.search}${shareHash}`);
    }, [shareHash, showingIndex]);

    const updateIndexQuery = (query: string) => {
        setIndexQuery(query);
        const hash = indexHash(query);
        if (window.location.hash !== hash) {
            window.history.replaceState(null, '', `${window.location.pathname}${window.location.search}${hash}`);
            setLocation(fixtureLocationFromHash());
        }
    };

    const logSubmit = (event: FormEvent<HTMLElement>) => {
        if (!(event.target instanceof HTMLFormElement)) return;
        const action = new URL(event.target.action, window.location.href);
        const submitter = event.nativeEvent instanceof SubmitEvent ? event.nativeEvent.submitter : null;
        const submitLabel = submitter?.textContent?.trim().replace(/\s+/g, ' ');
        const label = [
            `submit ${event.target.method.toUpperCase()} ${action.pathname}${action.search}${action.hash}`,
            submitLabel ? `by ${submitLabel}` : undefined,
            `in ${fixture.title} / ${variant.title}`,
        ]
            .filter(Boolean)
            .join(' ');
        const id = nextActionID.current++;
        const submit = { fixtureTitle: fixture.title, id, variantTitle: variant.title };
        pendingSubmit.current = submit;
        // Inertia fires `before` from the target submit handler. A microtask
        // can already run between capture and bubble listeners, so clear a
        // non-Inertia submit only after the whole event dispatch task.
        window.setTimeout(() => {
            if (pendingSubmit.current?.id === id) pendingSubmit.current = null;
        }, 0);
        setActions((current) => [{ id, label }, ...current].slice(0, 8));
    };

    return (
        <div className="fixture-shell">
            <nav className="fixture-nav" aria-label="Fixture navigation">
                <p className="fixture-brand">Inertia fixtures</p>
                <ul>
                    <li>
                        <a href="#index" aria-current={showingIndex ? 'page' : undefined}>
                            Fixture index
                        </a>
                    </li>
                    {fixtures.map((item) => (
                        <li key={item.id}>
                            <a
                                href={fixtureHref(item.id)}
                                aria-current={!showingIndex && item.id === fixture.id ? 'page' : undefined}
                            >
                                {item.title}
                            </a>
                        </li>
                    ))}
                </ul>
            </nav>
            <main className="fixture-main">
                {showingIndex ? (
                    <FixtureIndex hrefFor={fixtureHref} query={indexQuery} onQueryChange={updateIndexQuery} />
                ) : (
                    <>
                        <h1>{fixture.title}</h1>
                        <p className="fixture-description">{fixture.description}</p>
                        <nav className="fixture-variant-nav" aria-label={`${fixture.title} variants`}>
                            {fixture.variants.map((item) => (
                                <a
                                    href={fixtureHref(fixture.id, item.id)}
                                    aria-current={item.id === variant.id ? 'page' : undefined}
                                    key={item.id}
                                >
                                    {item.title}
                                </a>
                            ))}
                        </nav>
                        {variant.description && <p className="fixture-description">{variant.description}</p>}
                        <section
                            className="fixture-stage"
                            aria-label={`${fixture.title}: ${variant.title} fixture`}
                            key={variantKey}
                            onSubmitCapture={logSubmit}
                        >
                            {variant.render(values)}
                        </section>
                        {variant.controls && (
                            <form
                                className="fixture-controls"
                                aria-labelledby="fixture-controls-title"
                                onSubmit={(event) => event.preventDefault()}
                            >
                                <div className="fixture-controls-header">
                                    <h3 id="fixture-controls-title">Props</h3>
                                    <button
                                        type="button"
                                        className="btn"
                                        onClick={resetControls}
                                        disabled={!controlsHaveOverrides}
                                    >
                                        Reset
                                    </button>
                                </div>
                                {variant.controls.map((control) => {
                                    const controlID = `fixture-control-${fixture.id}-${variant.id}-${control.id}`;
                                    if (control.type === 'boolean') {
                                        return (
                                            <div className="fixture-control fixture-control-inline" key={control.id}>
                                                <input
                                                    id={controlID}
                                                    name={control.id}
                                                    type="checkbox"
                                                    checked={values[control.id] === true}
                                                    onChange={(event) =>
                                                        setControlValue(control.id, event.target.checked)
                                                    }
                                                />
                                                <label htmlFor={controlID}>{control.title}</label>
                                            </div>
                                        );
                                    }
                                    if (control.type === 'number') {
                                        return (
                                            <div className="fixture-control" key={control.id}>
                                                <label htmlFor={controlID}>{control.title}</label>
                                                <input
                                                    id={controlID}
                                                    name={control.id}
                                                    type="number"
                                                    min={control.min}
                                                    max={control.max}
                                                    step={control.step}
                                                    value={numberInputControlValue(
                                                        values[control.id],
                                                        control.defaultValue,
                                                    )}
                                                    onChange={(event) => {
                                                        if (event.target.value === '') {
                                                            setControlValue(control.id, '');
                                                            return;
                                                        }
                                                        const nextValue = event.target.valueAsNumber;
                                                        setControlValue(
                                                            control.id,
                                                            Number.isNaN(nextValue) ? control.defaultValue : nextValue,
                                                        );
                                                    }}
                                                />
                                            </div>
                                        );
                                    }
                                    if (control.type === 'select') {
                                        return (
                                            <div className="fixture-control" key={control.id}>
                                                <label htmlFor={controlID}>{control.title}</label>
                                                <select
                                                    id={controlID}
                                                    name={control.id}
                                                    value={stringControlValue(values[control.id], control.defaultValue)}
                                                    onChange={(event) =>
                                                        setControlValue(control.id, event.target.value)
                                                    }
                                                >
                                                    {control.options.map((option) => (
                                                        <option value={option.value} key={option.value}>
                                                            {option.label}
                                                        </option>
                                                    ))}
                                                </select>
                                            </div>
                                        );
                                    }
                                    return (
                                        <div className="fixture-control" key={control.id}>
                                            <label htmlFor={controlID}>{control.title}</label>
                                            <textarea
                                                id={controlID}
                                                name={control.id}
                                                rows={control.rows ?? 5}
                                                value={stringControlValue(values[control.id])}
                                                onChange={(event) => setControlValue(control.id, event.target.value)}
                                            />
                                        </div>
                                    );
                                })}
                            </form>
                        )}
                        <section className="fixture-actions" aria-labelledby="fixture-actions-title">
                            <div className="fixture-actions-header">
                                <h3 id="fixture-actions-title">Action log</h3>
                                <button
                                    type="button"
                                    className="btn"
                                    onClick={() => setActions([])}
                                    disabled={!actions.length}
                                >
                                    Clear
                                </button>
                            </div>
                            {actions.length ? (
                                <ol>
                                    {actions.map((action) => (
                                        <li key={action.id}>
                                            <span className="fixture-action-id">#{action.id}</span> {action.label}
                                            {action.submitID && (
                                                <span className="fixture-action-relation">
                                                    {' '}
                                                    for submit #{action.submitID}
                                                </span>
                                            )}
                                        </li>
                                    ))}
                                </ol>
                            ) : (
                                <p>Submit a form in the current fixture to record an action.</p>
                            )}
                        </section>
                    </>
                )}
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
    url: '/fixtures.html',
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
