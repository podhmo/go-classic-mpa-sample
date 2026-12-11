import { Form, Link } from '@inertiajs/react';

import { mergedMessages, text, useSharedProps } from '../../lib/page';
import { AppLayout } from '../../layouts/AppLayout';
import type { Messages } from '../../types';

type Props = {
    next: string;
    input: {
        name: string;
    };
    urls: {
        action: string;
        switch: string;
    };
    pageMessages: Messages;
};

export default function Register({ next, input, urls, pageMessages }: Props) {
    const shared = useSharedProps();
    const messages = mergedMessages(shared.messages, pageMessages);

    return (
        <AppLayout>
            <div className="page-head">
                <h1>{text(messages, 'AuthRegisterHeading')}</h1>
            </div>

            <Form method="post" action={urls.action} className="card auth-form" noValidate>
                {({ errors, processing }) => (
                    <>
                        <input type="hidden" name="next" value={next} />

                        <div className="field">
                            <label htmlFor="f-name">
                                {text(messages, 'AuthName')}{' '}
                                <span className="req" aria-hidden="true">
                                    *
                                </span>
                            </label>
                            <input
                                type="text"
                                id="f-name"
                                name="name"
                                defaultValue={input.name}
                                maxLength={100}
                                required
                                autoComplete="username"
                                autoCorrect="off"
                                autoCapitalize="none"
                                spellCheck={false}
                                enterKeyHint="next"
                                aria-invalid={Boolean(errors.name)}
                                aria-describedby={errors.name ? 'f-name-error' : undefined}
                                autoFocus={Boolean(errors.name)}
                            />
                            {errors.name && (
                                <p className="field-error" id="f-name-error">
                                    {errors.name}
                                </p>
                            )}
                        </div>

                        <div className="field">
                            <label htmlFor="f-password">
                                {text(messages, 'AuthPassword')}{' '}
                                <span className="req" aria-hidden="true">
                                    *
                                </span>
                            </label>
                            <input
                                type="password"
                                id="f-password"
                                name="password"
                                required
                                minLength={8}
                                maxLength={72}
                                autoComplete="new-password"
                                enterKeyHint="done"
                                aria-invalid={Boolean(errors.password)}
                                aria-describedby={`${errors.password ? 'f-password-error ' : ''}f-password-hint`}
                                autoFocus={Boolean(errors.password) && !errors.name}
                            />
                            {errors.password && (
                                <p className="field-error" id="f-password-error">
                                    {errors.password}
                                </p>
                            )}
                            <p className="field-hint" id="f-password-hint">
                                {text(messages, 'AuthPasswordHint')}
                            </p>
                        </div>

                        <div className="form-actions">
                            <button type="submit" className="btn btn-primary" disabled={processing}>
                                {text(messages, 'AuthRegister')}
                            </button>
                        </div>
                    </>
                )}
            </Form>

            <p className="auth-switch">
                <Link href={urls.switch}>{text(messages, 'AuthOtherLogin')}</Link>
            </p>
        </AppLayout>
    );
}
