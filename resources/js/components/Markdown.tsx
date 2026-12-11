import { Link } from '@inertiajs/react';
import type {
    BlockNode,
    InlineNode,
    InlineParseContext,
    InlineParseResult,
    MarkdownDocument,
    MarkdownExtension,
    TextNode,
} from '@tanstack/markdown';
import { calloutsExtension } from '@tanstack/markdown/extensions/callouts';
import { Markdown, type MarkdownComponents } from '@tanstack/markdown/react';
import {
    Children,
    cloneElement,
    isValidElement,
    useMemo,
    type ComponentPropsWithoutRef,
    type ReactElement,
    type ReactNode,
} from 'react';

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

const htmlBlockTags = new Set([
    'address',
    'article',
    'aside',
    'base',
    'basefont',
    'blockquote',
    'body',
    'caption',
    'center',
    'col',
    'colgroup',
    'dd',
    'details',
    'dialog',
    'dir',
    'div',
    'dl',
    'dt',
    'fieldset',
    'figcaption',
    'figure',
    'footer',
    'form',
    'frame',
    'frameset',
    'h1',
    'h2',
    'h3',
    'h4',
    'h5',
    'h6',
    'head',
    'header',
    'hr',
    'html',
    'iframe',
    'legend',
    'li',
    'link',
    'main',
    'menu',
    'menuitem',
    'nav',
    'noframes',
    'ol',
    'optgroup',
    'option',
    'p',
    'param',
    'search',
    'section',
    'summary',
    'table',
    'tbody',
    'td',
    'tfoot',
    'th',
    'thead',
    'title',
    'tr',
    'track',
    'ul',
]);

function startsHtmlBlock(value: string): boolean {
    const tag = /^<\/?([A-Za-z][A-Za-z0-9-]*)/.exec(value)?.[1]?.toLowerCase();
    return tag !== undefined && htmlBlockTags.has(tag);
}

function stripRawHtmlInlines(nodes: InlineNode[]): InlineNode[] {
    const result: InlineNode[] = [];
    let omittingHtmlBlock = false;
    for (const node of nodes) {
        if (omittingHtmlBlock) continue;
        if (node.type === 'inlineHtml') {
            const previous = result.at(-1);
            const startsLine =
                result.length === 0 ||
                previous?.type === 'break' ||
                (previous?.type === 'text' && previous.value.endsWith('\n'));
            if (startsLine && startsHtmlBlock(node.value)) {
                if (previous?.type === 'break') {
                    result.pop();
                } else if (previous?.type === 'text') {
                    const value = previous.value.replace(/\n$/, '');
                    if (value) {
                        result[result.length - 1] = { ...previous, value };
                    } else {
                        result.pop();
                    }
                }
                omittingHtmlBlock = true;
            }
            continue;
        }
        if ('children' in node && ['strong', 'emphasis', 'strike', 'link'].includes(node.type)) {
            result.push({ ...node, children: stripRawHtmlInlines(node.children) });
            continue;
        }
        result.push(node);
    }
    return result;
}

type SpecialHtmlBlock = { kind: 'self'; terminator: string } | { kind: 'tag'; tag: string };

function startsSpecialHtmlBlock(value: string): SpecialHtmlBlock | undefined {
    if (value.startsWith('<!--')) return { kind: 'self', terminator: '-->' };
    if (value.startsWith('<![CDATA[')) return { kind: 'self', terminator: ']]>' };
    if (value.startsWith('<?')) return { kind: 'self', terminator: '?>' };
    if (/^<![A-Za-z]/.test(value)) return { kind: 'self', terminator: '>' };
    const tag = /^<(script|pre|style|textarea)(?=[\s>])/i.exec(value)?.[1]?.toLowerCase();
    return tag ? { kind: 'tag', tag } : undefined;
}

function trimInlineTrailingNewline(nodes: InlineNode[]): InlineNode[] {
    const result = [...nodes];
    const previous = result.at(-1);
    if (previous?.type === 'break') {
        result.pop();
    } else if (previous?.type === 'text') {
        const value = previous.value.replace(/\n$/, '');
        if (value) {
            result[result.length - 1] = { ...previous, value };
        } else {
            result.pop();
        }
    }
    return result;
}

function inlineNodesAfterHtmlBlockEndLine(nodes: InlineNode[]): InlineNode[] {
    const result: InlineNode[] = [];
    let discardingEndLine = true;
    for (const node of nodes) {
        if (discardingEndLine) {
            if (node.type === 'break') {
                discardingEndLine = false;
            } else if (node.type === 'text') {
                const newline = node.value.indexOf('\n');
                if (newline !== -1) {
                    discardingEndLine = false;
                    const value = node.value.slice(newline + 1);
                    if (value) result.push({ ...node, value });
                }
            }
            continue;
        }
        result.push(node);
    }
    return result;
}

function splitSpecialHtmlBlock(
    children: InlineNode[],
): { before: InlineNode[]; after: InlineNode[]; consumesFollowing: boolean } | undefined {
    const prefix: InlineNode[] = [];
    for (const [index, node] of children.entries()) {
        if (node.type === 'inlineHtml') {
            const previous = prefix.at(-1);
            const startsLine =
                prefix.length === 0 ||
                previous?.type === 'break' ||
                (previous?.type === 'text' && previous.value.endsWith('\n'));
            const special = startsSpecialHtmlBlock(node.value);
            if (startsLine && special) {
                const before = trimInlineTrailingNewline(prefix);
                if (special.kind === 'self') {
                    return {
                        before,
                        after: node.value.includes(special.terminator)
                            ? inlineNodesAfterHtmlBlockEndLine(children.slice(index + 1))
                            : [],
                        consumesFollowing: !node.value.includes(special.terminator),
                    };
                }
                const close = `</${special.tag}`;
                for (let closeIndex = index + 1; closeIndex < children.length; closeIndex++) {
                    const candidate = children[closeIndex];
                    if (candidate.type === 'inlineHtml' && candidate.value.toLowerCase().startsWith(close)) {
                        return {
                            before,
                            after: inlineNodesAfterHtmlBlockEndLine(children.slice(closeIndex + 1)),
                            consumesFollowing: false,
                        };
                    }
                }
                return { before, after: [], consumesFollowing: true };
            }
        }
        prefix.push(node);
    }
    return undefined;
}

function hasInlineContent(nodes: InlineNode[]): boolean {
    return nodes.some((node) => node.type !== 'text' || node.value.trim() !== '');
}

type StrippedBlocks = { blocks: BlockNode[]; consumesFollowing: boolean };

function stripParagraphRawHtml(node: Extract<BlockNode, { type: 'paragraph' }>): StrippedBlocks {
    const split = splitSpecialHtmlBlock(node.children);
    if (!split) {
        return { blocks: [{ ...node, children: stripRawHtmlInlines(node.children) }], consumesFollowing: false };
    }

    const blocks: BlockNode[] = [];
    const before = stripRawHtmlInlines(split.before);
    if (hasInlineContent(before)) blocks.push({ ...node, children: before });
    if (split.after.length > 0) {
        const rest = stripParagraphRawHtml({ ...node, children: split.after });
        blocks.push(...rest.blocks);
        return { blocks, consumesFollowing: rest.consumesFollowing };
    }
    return { blocks, consumesFollowing: split.consumesFollowing };
}

function stripRawHtmlBlockList(nodes: BlockNode[]): StrippedBlocks {
    const blocks: BlockNode[] = [];
    let consumesFollowing = false;
    for (const node of nodes) {
        if (consumesFollowing) break;
        if (node.type === 'html') continue;
        switch (node.type) {
            case 'heading':
                blocks.push({ ...node, children: stripRawHtmlInlines(node.children) });
                break;
            case 'paragraph': {
                const stripped = stripParagraphRawHtml(node);
                blocks.push(...stripped.blocks);
                consumesFollowing = stripped.consumesFollowing;
                break;
            }
            case 'list': {
                const items = [];
                for (const item of node.items) {
                    const stripped = stripRawHtmlBlockList(item.children);
                    items.push({ ...item, children: stripped.blocks });
                    if (stripped.consumesFollowing) {
                        consumesFollowing = true;
                        break;
                    }
                }
                blocks.push({ ...node, items });
                break;
            }
            case 'blockquote':
            case 'callout':
            case 'component': {
                const stripped = stripRawHtmlBlockList(node.children);
                blocks.push({ ...node, children: stripped.blocks });
                consumesFollowing = stripped.consumesFollowing;
                break;
            }
            case 'footnotes': {
                const items = [];
                for (const item of node.items) {
                    const stripped = stripRawHtmlBlockList(item.children);
                    items.push({ ...item, children: stripped.blocks });
                    if (stripped.consumesFollowing) {
                        consumesFollowing = true;
                        break;
                    }
                }
                blocks.push({ ...node, items });
                break;
            }
            case 'table':
                blocks.push({
                    ...node,
                    header: node.header.map((cell) => ({ ...cell, children: stripRawHtmlInlines(cell.children) })),
                    rows: node.rows.map((row) =>
                        row.map((cell) => ({ ...cell, children: stripRawHtmlInlines(cell.children) })),
                    ),
                });
                break;
            default:
                blocks.push(node);
        }
    }
    return { blocks, consumesFollowing };
}

// allowHtml is enabled only so the parser exposes raw HTML nodes; this
// transform removes them before React rendering. Do not render without it.
const omitRawHtml: MarkdownExtension = {
    name: 'omit-raw-html',
    transformDocument(document: MarkdownDocument) {
        return { ...document, children: stripRawHtmlBlockList(document.children).blocks };
    },
};

const schemeAutolinkProtocol = /(?:https?|ftp):\/\//iy;
const schemeAutolinkBoundary = /(?<=[\p{L}\p{N}\p{M}_/@<\\])/uy;
const schemeAutolinkTerminator = /[\s\u007f<>"`\\]/;
const trailingAutolinkPunctuation = /[.,!?;:*_~]/;
const trailingAutolinkEntity = /&(?:[A-Za-z][A-Za-z0-9]*|#[0-9]+|#x[0-9A-Fa-f]+);$/;

function trimAutolinkEnd(value: string): number {
    let end = value.length;
    for (;;) {
        const before = end;
        const entity = trailingAutolinkEntity.exec(value.slice(0, end));
        if (entity) end -= entity[0].length;
        while (end > 0 && trailingAutolinkPunctuation.test(value[end - 1])) end--;
        if (end === before) return end;
    }
}

function parseSchemeAutolink({ source, index, options, inLink }: InlineParseContext): InlineParseResult | undefined {
    if (inLink) return undefined;
    const angle = source[index] === '<';
    schemeAutolinkBoundary.lastIndex = index;
    if (!angle && schemeAutolinkBoundary.test(source)) return undefined;
    const start = index + Number(angle);
    schemeAutolinkProtocol.lastIndex = start;
    if (!schemeAutolinkProtocol.test(source)) return undefined;

    let end = schemeAutolinkProtocol.lastIndex;
    const depth = [0, 0, 0];
    while (end < source.length) {
        const char = source[end];
        if (char.charCodeAt(0) <= 0x20 || schemeAutolinkTerminator.test(char)) break;
        if (!angle) {
            const open = '([{'.indexOf(char);
            const close = ')]}'.indexOf(char);
            if (open !== -1) depth[open]++;
            if (close !== -1 && depth[close]-- === 0) break;
        }
        end++;
    }
    if (!angle) end = Math.min(end, start + trimAutolinkEnd(source.slice(start, end)));
    const url = source.slice(start, end);
    const closed = !angle || source[end] === '>';
    const length = end + Number(angle && closed) - index;
    let valid = closed && url.length > schemeAutolinkProtocol.lastIndex - start;
    if (valid) {
        try {
            new URL(url);
        } catch {
            valid = false;
        }
    }
    const href = valid ? (options.urlTransform ? options.urlTransform(url, 'link', url) : url) : null;
    const label = { type: 'text', value: valid ? url : source.slice(index, index + length) } as const;
    return { length, node: href ? { type: 'link' as const, href, children: [label] } : label };
}

const schemeAutolinks: MarkdownExtension = {
    name: 'scheme-autolinks',
    inlineParser: { markers: 'hHfF<', parse: parseSchemeAutolink },
};

const looseAutolinkPattern =
    /(?<![\p{L}\p{N}\p{M}_/@\\])(www\.[^\s<>"`\\]+|[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,})/gu;
function trimAutolinkCandidate(value: string) {
    let end = value.length;
    const pairs: Record<string, string> = { ')': '(', ']': '[', '}': '{' };
    for (;;) {
        const before = end;
        end = trimAutolinkEnd(value.slice(0, end));
        while (end > 0 && value[end - 1] in pairs) {
            const close = value[end - 1];
            const open = pairs[close];
            const candidate = value.slice(0, end);
            const opens = candidate.split(open).length - 1;
            const closes = candidate.split(close).length - 1;
            if (closes <= opens) break;
            end--;
        }
        if (end === before) break;
    }
    return value.slice(0, end);
}

function autolinkTextNode(node: TextNode): InlineNode[] {
    const nodes: InlineNode[] = [];
    let last = 0;
    for (const match of node.value.matchAll(looseAutolinkPattern)) {
        const raw = match[0];
        const candidate = trimAutolinkCandidate(raw);
        if (!candidate || match.index === undefined) continue;

        const start = match.index;
        const end = start + candidate.length;
        if (start > last) nodes.push({ type: 'text', value: node.value.slice(last, start) });
        const href = candidate.startsWith('www.') ? `http://${candidate}` : `mailto:${candidate}`;
        nodes.push({ type: 'link', href, children: [{ type: 'text', value: candidate }] });
        last = end;
    }
    if (!nodes.length) return [node];
    if (last < node.value.length) nodes.push({ type: 'text', value: node.value.slice(last) });
    return nodes;
}

function looseAutolinkNodes(nodes: InlineNode[]): InlineNode[] {
    return nodes.flatMap((node) => {
        if (node.type === 'text') return autolinkTextNode(node);
        if ('children' in node && ['strong', 'emphasis', 'strike'].includes(node.type)) {
            return [{ ...node, children: looseAutolinkNodes(node.children) }];
        }
        return [node];
    });
}

const looseAutolinks: MarkdownExtension = {
    name: 'loose-autolinks',
    transformInline: looseAutolinkNodes,
};

const alertIconPaths = {
    note: 'M0 8a8 8 0 1 1 16 0A8 8 0 0 1 0 8Zm8-6.5a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13ZM6.5 7.75A.75.75 0 0 1 7.25 7h1a.75.75 0 0 1 .75.75v2.75h.25a.75.75 0 0 1 0 1.5h-2a.75.75 0 0 1 0-1.5h.25v-2h-.25a.75.75 0 0 1-.75-.75ZM8 6a1 1 0 1 1 0-2 1 1 0 0 1 0 2Z',
    tip: 'M8 1.5c-2.363 0-4 1.69-4 3.75 0 .984.424 1.625.984 2.304l.214.253c.223.264.47.556.673.848.284.411.537.896.621 1.49a.75.75 0 0 1-1.484.211c-.04-.282-.163-.547-.37-.847a8.456 8.456 0 0 0-.542-.68c-.084-.1-.173-.205-.268-.32C3.201 7.75 2.5 6.766 2.5 5.25 2.5 2.31 4.863 0 8 0s5.5 2.31 5.5 5.25c0 1.516-.701 2.5-1.328 3.259-.095.115-.184.22-.268.319-.207.245-.383.453-.541.681-.208.3-.33.565-.37.847a.751.751 0 0 1-1.485-.212c.084-.593.337-1.078.621-1.489.203-.292.45-.584.673-.848.075-.088.147-.173.213-.253.561-.679.985-1.32.985-2.304 0-2.06-1.637-3.75-4-3.75ZM5.75 12h4.5a.75.75 0 0 1 0 1.5h-4.5a.75.75 0 0 1 0-1.5ZM6 15.25a.75.75 0 0 1 .75-.75h2.5a.75.75 0 0 1 0 1.5h-2.5a.75.75 0 0 1-.75-.75Z',
    important:
        'M0 1.75C0 .784.784 0 1.75 0h12.5C15.216 0 16 .784 16 1.75v9.5A1.75 1.75 0 0 1 14.25 13H8.06l-2.573 2.573A1.458 1.458 0 0 1 3 14.543V13H1.75A1.75 1.75 0 0 1 0 11.25Zm1.75-.25a.25.25 0 0 0-.25.25v9.5c0 .138.112.25.25.25h2a.75.75 0 0 1 .75.75v2.19l2.72-2.72a.749.749 0 0 1 .53-.22h6.5a.25.25 0 0 0 .25-.25v-9.5Zm7 2.25v2.5a.75.75 0 0 1-1.5 0v-2.5a.75.75 0 0 1 1.5 0ZM9 9a1 1 0 1 1-2 0 1 1 0 0 1 2 0Z',
    warning:
        'M6.457 1.047c.659-1.234 2.427-1.234 3.086 0l6.082 11.378A1.75 1.75 0 0 1 14.082 15H1.918a1.75 1.75 0 0 1-1.543-2.575Zm1.763.707a.25.25 0 0 0-.44 0L1.698 13.132a.25.25 0 0 0 .22.368h12.164a.25.25 0 0 0 .22-.368Zm.53 3.996v2.5a.75.75 0 0 1-1.5 0v-2.5a.75.75 0 0 1 1.5 0ZM9 11a1 1 0 1 1-2 0 1 1 0 0 1 2 0Z',
    caution:
        'M4.47.22A.749.749 0 0 1 5 0h6c.199 0 .389.079.53.22l4.25 4.25c.141.14.22.331.22.53v6a.749.749 0 0 1-.22.53l-4.25 4.25A.749.749 0 0 1 11 16H5a.749.749 0 0 1-.53-.22L.22 11.53A.749.749 0 0 1 0 11V5c0-.199.079-.389.22-.53Zm.84 1.28L1.5 5.31v5.38l3.81 3.81h5.38l3.81-3.81V5.31L10.69 1.5ZM8 4a.75.75 0 0 1 .75.75v3.5a.75.75 0 0 1-1.5 0v-3.5a.75.75 0 0 1 .75-.75Zm0 8a1 1 0 1 1 0-2 1 1 0 0 1 0 2Z',
} as const;

type AlertKind = keyof typeof alertIconPaths;

function AlertIcon({ kind }: { kind: AlertKind }) {
    const iconKind = kind === 'note' ? 'info' : kind;
    return (
        <svg
            className={`markdown-icon markdown-icon-${iconKind} mr-2`}
            viewBox="0 0 16 16"
            width="16"
            height="16"
            aria-hidden="true"
        >
            <path d={alertIconPaths[kind]} />
        </svg>
    );
}

function isAlertContent(className: unknown): boolean {
    return typeof className === 'string' && className.includes('markdown-alert-content');
}

function alertKind(className: unknown): AlertKind | undefined {
    if (typeof className !== 'string' || isAlertContent(className)) return undefined;
    const match = /(?:^|\s)markdown-alert-(note|tip|important|warning|caution)(?:\s|$)/.exec(className);
    return match?.[1] as AlertKind | undefined;
}

function withAlertIcon(children: ReactNode, kind: AlertKind) {
    return Children.map(children, (child, index) => {
        if (index !== 0 || !isValidElement(child)) return child;
        const title = child as ReactElement<{ children?: ReactNode }>;
        return cloneElement(title, undefined, <AlertIcon kind={kind} />, title.props.children);
    });
}

function AlertDiv(props: ComponentPropsWithoutRef<'div'>) {
    if (isAlertContent(props.className)) return <>{props.children}</>;
    const kind = alertKind(props.className);
    if (!kind) return <div {...props} />;
    return <div {...props}>{withAlertIcon(props.children, kind)}</div>;
}

function AlertDetails(props: ComponentPropsWithoutRef<'details'>) {
    const kind = alertKind(props.className);
    if (!kind) return <details {...props} />;
    return <details {...props}>{withAlertIcon(props.children, kind)}</details>;
}

const neutralizedDangerousURL = '#zatudan-neutralized-dangerous-url';

function urlTransform(value: string, _type: 'image' | 'link', defaultUrl: string) {
    if (defaultUrl === '' && value.trim() !== '') return neutralizedDangerousURL;
    return defaultUrl;
}

function neutralizedURL(value: unknown): string {
    return value === neutralizedDangerousURL ? '' : typeof value === 'string' ? value : '';
}

const components = {
    div: AlertDiv,
    details: AlertDetails,
    a(props) {
        const href = neutralizedURL(props.href);
        if (href.startsWith('/')) {
            return (
                <Link href={href} className={props.className} style={props.style} title={props.title}>
                    {props.children}
                </Link>
            );
        }
        return <a {...props} href={href} />;
    },
    img(props) {
        return <img {...props} src={neutralizedURL(props.src)} />;
    },
} satisfies MarkdownComponents;

export function IssueMarkdown({ source, issueURLTemplate }: { source: string; issueURLTemplate: string }) {
    const extensions = useMemo(
        () => [
            calloutsExtension(),
            schemeAutolinks,
            issueReferences(issueURLTemplate),
            looseAutolinks,
            omitRawHtml,
            hardwraps,
        ],
        [issueURLTemplate],
    );
    return (
        <Markdown extensions={extensions} components={components} urlTransform={urlTransform} allowHtml>
            {source}
        </Markdown>
    );
}
