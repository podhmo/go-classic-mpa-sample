import { Link } from '@inertiajs/react';
import type { InlineNode, MarkdownExtension } from '@tanstack/markdown';
import { autolinksExtension } from '@tanstack/markdown/extensions/autolinks';
import { calloutsExtension } from '@tanstack/markdown/extensions/callouts';
import { Markdown, type MarkdownComponents } from '@tanstack/markdown/react';
import { useMemo } from 'react';

function hardwrapNodes(nodes: InlineNode[]): InlineNode[] {
    return nodes.flatMap((node) => {
        if (node.type === 'text' && node.value.includes('\n')) {
            return node.value
                .split('\n')
                .flatMap((part, index, parts) => [
                    ...(part ? [{ type: 'text', value: part } as const] : []),
                    ...(index < parts.length - 1 ? [{ type: 'break' } as const] : []),
                ]);
        }
        if ('children' in node && ['strong', 'emphasis', 'strike', 'link'].includes(node.type)) {
            return [{ ...node, children: hardwrapNodes(node.children) }];
        }
        return [node];
    });
}

const hardwraps: MarkdownExtension = {
    name: 'hardwraps',
    transformInline: hardwrapNodes,
};

const issueReferences = (issueURLTemplate: string): MarkdownExtension => ({
    name: 'issue-references',
    inlineParser: {
        markers: '#',
        parse({ source, index, inLink }) {
            if (inLink) return undefined;
            const before = index === 0 ? '' : source[index - 1];
            if (before && /[\w#]/.test(before)) return undefined;
            const match = /^#([0-9]+)/.exec(source.slice(index));
            if (!match) return undefined;
            return {
                length: match[0].length,
                node: {
                    type: 'link',
                    href: issueURLTemplate.replace('__ID__', match[1]),
                    children: [{ type: 'text', value: match[0] }],
                },
            };
        },
    },
});

const components = {
    a(props) {
        const href = props.href ?? '';
        if (href.startsWith('/')) {
            return (
                <Link href={href} className={props.className} style={props.style} title={props.title}>
                    {props.children}
                </Link>
            );
        }
        return <a {...props} href={href} />;
    },
} satisfies MarkdownComponents;

export function IssueMarkdown({ source, issueURLTemplate }: { source: string; issueURLTemplate: string }) {
    const extensions = useMemo(
        () => [calloutsExtension(), autolinksExtension(), issueReferences(issueURLTemplate), hardwraps],
        [issueURLTemplate],
    );
    return (
        <Markdown extensions={extensions} components={components}>
            {source}
        </Markdown>
    );
}
