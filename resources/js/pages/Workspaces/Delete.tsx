import { Form, Link } from '@inertiajs/react';

import { mergedMessages, text, useSharedProps } from '../../lib/page';
import { AppLayout } from '../../layouts/AppLayout';
import type { Messages } from '../../types';

type Props = {
    workspace: {
        slug: string;
        issuesCount: number;
        discussionsCount: number;
    };
    deleteDescriptionHTML: string;
    urls: {
        destroy: string;
        index: string;
    };
    pageMessages: Messages;
};

export default function Delete({ workspace, deleteDescriptionHTML, urls, pageMessages }: Props) {
    const shared = useSharedProps();
    const messages = mergedMessages(shared.messages, pageMessages);

    return (
        <AppLayout>
            <h1>{text(messages, 'DeleteWorkspaceH', workspace.slug)}</h1>
            <p dangerouslySetInnerHTML={{ __html: deleteDescriptionHTML }} />
            <Form method="post" action={urls.destroy} className="form-actions">
                {({ errors, processing }) => (
                    <>
                        <p className={errors.workspace ? 'field-error' : undefined}>
                            {errors.workspace ?? text(messages, 'DeleteLastWorkspace')}
                        </p>
                        <Link className="btn btn-quiet" href={urls.index}>
                            {text(messages, 'BtnCancel')}
                        </Link>
                        <button type="submit" className="btn btn-danger" disabled={processing}>
                            {text(messages, 'BtnDeleteWorkspace')}
                        </button>
                    </>
                )}
            </Form>
        </AppLayout>
    );
}
