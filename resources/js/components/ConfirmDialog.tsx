import { Form } from '@inertiajs/react';
import type React from 'react';
import { useEffect } from 'react';

type ConfirmDialogProps = {
    action: string;
    cancelLabel: string;
    confirmLabel: string;
    description: React.ReactNode;
    dialogRef: React.RefObject<HTMLDialogElement | null>;
    idPrefix: string;
    title: string;
    warning?: React.ReactNode;
};

export function ConfirmDialog({
    action,
    cancelLabel,
    confirmLabel,
    description,
    dialogRef,
    idPrefix,
    title,
    warning,
}: ConfirmDialogProps) {
    const titleId = `${idPrefix}-title`;
    const descriptionId = `${idPrefix}-description`;
    const warningId = `${idPrefix}-warning`;
    const describedBy = warning ? `${descriptionId} ${warningId}` : descriptionId;

    useEffect(() => {
        const dialog = dialogRef.current;
        if (!dialog || 'closedBy' in HTMLDialogElement.prototype) {
            return undefined;
        }

        let pressedOutside = false;
        const outside = (event: PointerEvent) => {
            const rect = dialog.getBoundingClientRect();
            return (
                event.clientX < rect.left ||
                event.clientX > rect.right ||
                event.clientY < rect.top ||
                event.clientY > rect.bottom
            );
        };
        const onPointerDown = (event: PointerEvent) => {
            pressedOutside = outside(event);
        };
        const onPointerUp = (event: PointerEvent) => {
            if (pressedOutside && outside(event)) {
                dialog.close();
            }
            pressedOutside = false;
        };
        dialog.addEventListener('pointerdown', onPointerDown);
        dialog.addEventListener('pointerup', onPointerUp);
        return () => {
            dialog.removeEventListener('pointerdown', onPointerDown);
            dialog.removeEventListener('pointerup', onPointerUp);
        };
    }, [dialogRef]);

    return (
        <dialog
            ref={dialogRef}
            className="confirm-dialog"
            aria-labelledby={titleId}
            aria-describedby={describedBy}
            {...({ closedby: 'any' } as Record<string, string>)}
        >
            <h1 id={titleId}>{title}</h1>
            <p id={descriptionId}>{description}</p>
            {warning && <p id={warningId}>{warning}</p>}
            <Form method="post" action={action} className="form-actions">
                {({ processing }) => (
                    <>
                        <button type="button" className="btn" autoFocus onClick={() => dialogRef.current?.close()}>
                            {cancelLabel}
                        </button>
                        <button type="submit" className="btn btn-danger" disabled={processing}>
                            {confirmLabel}
                        </button>
                    </>
                )}
            </Form>
        </dialog>
    );
}
