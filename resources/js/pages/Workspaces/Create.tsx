import { Form, Link } from '@inertiajs/react';

import { mergedMessages, text, useSharedProps } from '../../lib/page';
import { AppLayout } from '../../layouts/AppLayout';
import type { Messages } from '../../types';

type Props = {
    input: {
        slug: string;
        name: string;
        description: string;
    };
    urls: {
        action: string;
        index: string;
    };
    pageMessages: Messages;
};

export default function Create({ input, urls, pageMessages }: Props) {
    const shared = useSharedProps();
    const messages = mergedMessages(shared.messages, pageMessages);

    return (
        <AppLayout>
            <h1>{text(messages, 'NewWorkspace')}</h1>
            <Form method="post" action={urls.action} className="form" noValidate>
                {({ errors, processing }) => (
                    <>
                        <div className="field">
                            <label htmlFor="slug">{text(messages, 'FieldSlug')}</label>
                            <input
                                type="text"
                                id="slug"
                                name="slug"
                                defaultValue={input.slug}
                                required
                                pattern="[a-z0-9][a-z0-9_-]*"
                                maxLength={63}
                                autoComplete="off"
                                aria-describedby={`slug-hint${errors.slug ? ' slug-error' : ''}`}
                                aria-invalid={Boolean(errors.slug)}
                            />
                            {errors.slug && (
                                <p className="field-error" id="slug-error">
                                    {errors.slug}
                                </p>
                            )}
                            <p className="field-hint" id="slug-hint">
                                {text(messages, 'SlugHint')}
                            </p>
                        </div>

                        <div className="field">
                            <label htmlFor="name">{text(messages, 'FieldName')}</label>
                            <input
                                type="text"
                                id="name"
                                name="name"
                                defaultValue={input.name}
                                maxLength={200}
                                autoComplete="off"
                                aria-describedby={`name-hint${errors.name ? ' name-error' : ''}`}
                                aria-invalid={Boolean(errors.name)}
                            />
                            {errors.name && (
                                <p className="field-error" id="name-error">
                                    {errors.name}
                                </p>
                            )}
                            <p className="field-hint" id="name-hint">
                                {text(messages, 'NameHint')}
                            </p>
                        </div>

                        <div className="field">
                            <label htmlFor="description">{text(messages, 'FieldDescription')}</label>
                            <textarea
                                id="description"
                                name="description"
                                rows={3}
                                defaultValue={input.description}
                                aria-invalid={Boolean(errors.description)}
                                aria-describedby={errors.description ? 'description-error' : undefined}
                            />
                            {errors.description && (
                                <p className="field-error" id="description-error">
                                    {errors.description}
                                </p>
                            )}
                        </div>

                        <div className="form-actions">
                            <Link className="btn btn-quiet" href={urls.index}>
                                {text(messages, 'BtnCancel')}
                            </Link>
                            <button type="submit" className="btn btn-primary" disabled={processing}>
                                {text(messages, 'CreateWorkspace')}
                            </button>
                        </div>
                    </>
                )}
            </Form>
        </AppLayout>
    );
}
