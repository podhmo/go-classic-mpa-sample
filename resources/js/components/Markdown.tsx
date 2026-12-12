import { Link } from '@inertiajs/react';
import type {
    BlockNode,
    InlineNode,
    InlineParseContext,
    InlineParseResult,
    MarkdownDocument,
    MarkdownExtension,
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

let namedEntityDecoder: HTMLTextAreaElement | undefined;

function decodeNamedEntityReference(reference: string) {
    namedEntityDecoder ??= document.createElement('textarea');
    namedEntityDecoder.innerHTML = reference;
    return namedEntityDecoder.value;
}

function parseEntityReference({ source, index }: InlineParseContext): InlineParseResult | undefined {
    if (source[index] !== '&') return undefined;
    const rest = source.slice(index, index + 34);
    const numeric = /^&#([0-9]{1,7});/.exec(rest) ?? /^&#[xX]([0-9A-Fa-f]{1,6});/.exec(rest);
    if (numeric) {
        const radix = numeric[0][2].toLowerCase() === 'x' ? 16 : 10;
        const codePoint = Number.parseInt(numeric[1], radix);
        const valid = codePoint !== 0 && codePoint <= 0x10ffff && !(codePoint >= 0xd800 && codePoint <= 0xdfff);
        return {
            length: numeric[0].length,
            node: { type: 'text', value: String.fromCodePoint(valid ? codePoint : 0xfffd) },
        };
    }
    const named = /^&([A-Za-z0-9]+);/.exec(rest);
    if (!named) return undefined;
    const value = decodeNamedEntityReference(named[0]);
    if (value === named[0]) return undefined;
    // Legacy HTML entities such as `&not` let the browser consume only a
    // prefix of unknown input like `&notit;`. A strict entity never leaves an
    // unconsumed suffix, so the only valid decoded semicolon is `&semi;`.
    if (named[0] !== '&semi;' && value.includes(';')) return undefined;
    return { length: named[0].length, node: { type: 'text', value } };
}

// Numeric references keep CommonMark/goldmark code point semantics rather than
// the HTML spec's C1 control remapping. Named references use the browser's
// HTML5 table. The candidate regexp only accepts a semicolon-terminated
// alphanumeric reference, so the textarea never parses markup; partial legacy
// prefix decoding is rejected above.
const entityReferences: MarkdownExtension = {
    name: 'entity-references',
    inlineParser: { markers: '&', parse: parseEntityReference },
};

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
const angleSchemeAutolinkTerminator = /[\s\u007f<>"`\\]/;
const trailingAutolinkPunctuation = /[?!.,:*_~'"]/;

function isASCIIAlphaNumeric(char: string | undefined): boolean {
    return (
        char !== undefined &&
        ((char >= '0' && char <= '9') || (char >= 'A' && char <= 'Z') || (char >= 'a' && char <= 'z'))
    );
}

function scanDomainLabel(value: string, start: number): number {
    if (!isASCIIAlphaNumeric(value[start])) return 0;
    const limit = Math.min(value.length, start + 63);
    let end = start + 1;
    while (end < limit && (isASCIIAlphaNumeric(value[end]) || value[end] === '-')) end++;
    while (end > start + 1 && value[end - 1] === '-') end--;
    return end - start;
}

function scanDomain(value: string, start: number): number {
    let length = scanDomainLabel(value, start);
    if (length === 0) return 0;
    for (;;) {
        const dot = start + length;
        if (value[dot] !== '.') break;
        const label = scanDomainLabel(value, dot + 1);
        if (label === 0) break;
        length += 1 + label;
        if (length > 255) return 0;
    }
    return length;
}

function scanAutolinkTail(value: string, start: number, initialEnd: number): number {
    let end = initialEnd;
    while (end < value.length && !/\s/.test(value[end]) && value[end] !== '<') end++;
    const backslash = value.indexOf('\\', start);
    if (backslash !== -1 && backslash < end) end = backslash;
    return end;
}

function trimGoldmarkAutolinkEnd(value: string): number {
    let end = value.length;
    const opening = value.split('(').length - 1;
    let closing = value.split(')').length - 1;
    while (end > 1) {
        const char = value[end - 1];
        if (trailingAutolinkPunctuation.test(char)) {
            end--;
            continue;
        }
        if (char === ')') {
            if (closing <= opening) break;
            closing--;
            end--;
            continue;
        }
        if (char === ';') {
            let entityStart = end - 2;
            for (; entityStart > 0; entityStart--) {
                if (!isASCIIAlphaNumeric(value[entityStart])) break;
            }
            if (entityStart === end - 2 || value[entityStart] !== '&') break;
            end = entityStart;
            continue;
        }
        break;
    }
    return end;
}

function hasGoldmarkAutolinkBoundary(source: string, index: number): boolean {
    if (index === 0) return true;
    const before = source[index - 1];
    return /\s/.test(before) || before === '*' || before === '_' || before === '~' || before === '(';
}

function parseBareSchemeAutolink(
    source: string,
    index: number,
    options: InlineParseContext['options'],
): InlineParseResult | undefined {
    if (!hasGoldmarkAutolinkBoundary(source, index)) return undefined;
    schemeAutolinkProtocol.lastIndex = index;
    if (!schemeAutolinkProtocol.test(source)) return undefined;

    const domainStart = schemeAutolinkProtocol.lastIndex;
    const domainLength = scanDomain(source, domainStart);
    if (domainLength === 0) return undefined;
    const rawEnd = scanAutolinkTail(source, index, domainStart + domainLength);
    const end = index + trimGoldmarkAutolinkEnd(source.slice(index, rawEnd));
    if (end <= domainStart) return undefined;

    const url = source.slice(index, end);
    const href = options.urlTransform ? options.urlTransform(url, 'link', url) : url;
    const label = { type: 'text', value: url } as const;
    return {
        length: url.length,
        node: href ? { type: 'link' as const, href, children: [label] } : label,
    };
}

function parseSchemeAutolink({ source, index, options, inLink }: InlineParseContext): InlineParseResult | undefined {
    if (inLink) return undefined;
    if (source[index] !== '<') return parseBareSchemeAutolink(source, index, options);

    const start = index + 1;
    schemeAutolinkProtocol.lastIndex = start;
    if (!schemeAutolinkProtocol.test(source)) return undefined;

    let end = schemeAutolinkProtocol.lastIndex;
    while (end < source.length) {
        const char = source[end];
        if (char.charCodeAt(0) <= 0x20 || angleSchemeAutolinkTerminator.test(char)) break;
        end++;
    }
    const url = source.slice(start, end);
    const closed = source[end] === '>';
    const length = end + Number(closed) - index;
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

const emailLocalChars = new Set("!#$%&'*+-./0123456789=?ABCDEFGHIJKLMNOPQRSTUVWXYZ^_`abcdefghijklmnopqrstuvwxyz{|}~");

function scanEmail(value: string, start: number): number {
    // Goldmark rejects punctuation-initial email candidates. This also keeps
    // email scanning from consuming opening emphasis delimiters.
    if (!isASCIIAlphaNumeric(value[start])) return -1;
    const limit = Math.min(value.length, start + 64);
    let end = start;
    while (end < limit && emailLocalChars.has(value[end])) end++;
    if (end === start || value[end] !== '@') return -1;
    const domainStart = end + 1;
    if (domainStart >= value.length) return -1;
    const domainLength = scanDomain(value, domainStart);
    if (domainLength === 0) return -1;

    let stop = domainStart + domainLength;
    const domain = value.slice(domainStart, stop - 1);
    if (!domain.includes('.')) return -1;
    if (value[stop - 1] === '.') stop--;
    if (stop < value.length && (value[stop] === '-' || value[stop] === '_')) return -1;
    return stop - start;
}

function parseLooseAutolink({ source, index, options, inLink }: InlineParseContext): InlineParseResult | undefined {
    if (inLink || !hasGoldmarkAutolinkBoundary(source, index)) return undefined;

    let kind: 'www' | 'email' | undefined;
    let scanLength = -1;
    if (source.startsWith('www.', index)) {
        const domainLength = scanDomain(source, index);
        if (domainLength > 'www.'.length) {
            kind = 'www';
            const rawEnd = scanAutolinkTail(source, index, index + domainLength);
            scanLength = trimGoldmarkAutolinkEnd(source.slice(index, rawEnd));
        }
    }
    if (kind === undefined) {
        const emailLength = scanEmail(source, index);
        if (emailLength !== -1) {
            kind = 'email';
            scanLength = trimGoldmarkAutolinkEnd(source.slice(index, index + emailLength));
        }
    }
    if (kind === undefined || scanLength <= 0) return undefined;

    const text = source.slice(index, index + scanLength);
    const rawHref = kind === 'www' ? `http://${text}` : `mailto:${text}`;
    const href = options.urlTransform ? options.urlTransform(rawHref, 'link', rawHref) : rawHref;
    const label = { type: 'text', value: text } as const;
    return {
        length: scanLength,
        node: href ? { type: 'link' as const, href, children: [label] } : label,
    };
}

const looseAutolinkMarkers = 'abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789';
const looseAutolinks: MarkdownExtension = {
    name: 'loose-autolinks',
    inlineParser: { markers: looseAutolinkMarkers, parse: parseLooseAutolink },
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
        const src = neutralizedURL(props.src);
        if (src !== '') return <img {...props} src={src} />;
        // React deliberately drops an empty img src prop. Goldmark keeps the
        // empty attribute for a neutralized dangerous URL, so restore it
        // outside the VDOM in this CSR-only renderer.
        return (
            <img
                {...props}
                src={undefined}
                ref={(element) => {
                    element?.setAttribute('src', '');
                }}
            />
        );
    },
} satisfies MarkdownComponents;

export function IssueMarkdown({ source, issueURLTemplate }: { source: string; issueURLTemplate: string }) {
    const extensions = useMemo(
        () => [
            calloutsExtension(),
            schemeAutolinks,
            issueReferences(issueURLTemplate),
            looseAutolinks,
            entityReferences,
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
