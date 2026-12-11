import { AppLayout } from '../layouts/AppLayout';

type Props = {
    error: {
        status: number;
        message: string;
    };
};

export default function Error({ error }: Props) {
    return (
        <AppLayout>
            <div className="empty-state">
                <h1>{error.status}</h1>
                <p className="empty-lead">{error.message}</p>
            </div>
        </AppLayout>
    );
}
