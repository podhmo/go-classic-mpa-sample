import { expect, it } from 'vitest';
import { render } from 'vitest-browser-react';

import '../../../static/app.css';
import { IssueMarkdown } from '../Markdown';

function renderMarkdown(source: string) {
    return render(
        <div className="markdown-body" style={{ width: 320, padding: 16, background: 'white' }}>
            <IssueMarkdown source={source} issueURLTemplate="/w/default/issues/__ID__" />
        </div>,
    );
}

it('links www URLs and email addresses like goldmark', async () => {
    await renderMarkdown('www.example.com and user@example.com');

    expect(document.querySelector<HTMLAnchorElement>('a[href="http://www.example.com"]')?.textContent).toBe(
        'www.example.com',
    );
    expect(document.querySelector<HTMLAnchorElement>('a[href="mailto:user@example.com"]')?.textContent).toBe(
        'user@example.com',
    );
});

it('matches goldmark autolink boundaries and nesting rules', async () => {
    await renderMarkdown(
        'see www.example.com. **www.example.com** `www.example.com` [www.example.com](https://example.com)',
    );

    const links = [...document.querySelectorAll<HTMLAnchorElement>('a')];
    expect(links.map((link) => [link.textContent, link.getAttribute('href')])).toEqual([
        ['www.example.com', 'http://www.example.com'],
        ['www.example.com', 'http://www.example.com'],
        ['www.example.com', 'https://example.com'],
    ]);
    expect(document.querySelector('strong a')).not.toBeNull();
    expect(document.querySelector('code a')).toBeNull();
});

it('matches goldmark autolink trailing punctuation and entity rules', async () => {
    await renderMarkdown('(www.example.com/x.)\n\nwww.google.com/search?q=commonmark&hl;');

    const links = [...document.querySelectorAll<HTMLAnchorElement>('a')];
    expect(links.map((link) => [link.textContent, link.getAttribute('href')])).toEqual([
        ['www.example.com/x', 'http://www.example.com/x'],
        ['www.google.com/search?q=commonmark', 'http://www.google.com/search?q=commonmark'],
    ]);
    expect(document.querySelector('.markdown-body')?.textContent).toContain('(www.example.com/x.)');
    expect(document.querySelector('.markdown-body')?.textContent).toContain('&hl;');
});

it('decodes core entity references without reprocessing escaped ampersands', async () => {
    await renderMarkdown('&amp; &lt; &gt; &quot; &apos; &#38; &#x26;\n\n**bold &amp;**\n\n\\&amp; \\\\&amp;');

    const paragraphs = [...document.querySelectorAll<HTMLParagraphElement>('.markdown-body p')];
    expect(paragraphs[0].textContent).toBe('& < > " \' & &');
    expect(paragraphs[1].querySelector('strong')?.textContent).toBe('bold &');
    expect(paragraphs[2].textContent).toBe('&amp; \\&');
});

it('decodes strict HTML5 named entities without legacy semicolonless decoding', async () => {
    await renderMarkdown('&copy; &nbsp; &NotEqualTilde; &notin; &semi; &notit; &copyx; &copy &amp');

    expect(document.querySelector('.markdown-body p')?.textContent).toBe(
        `© ${String.fromCharCode(0xa0)} ≂̸ ∉ ; &notit; &copyx; &copy &amp`,
    );
});

it('decodes long and multi-codepoint HTML5 named entities', async () => {
    await renderMarkdown('&CounterClockwiseContourIntegral; &DiacriticalDoubleAcute; &NegativeVeryThinSpace;');

    expect(document.querySelector('.markdown-body p')?.textContent).toBe('∳ ˝ ​');
});

it('keeps goldmark numeric reference semantics for C1 controls', async () => {
    await renderMarkdown('&#x80; &#0; &#xD800; &#x1F600;');

    const text = document.querySelector('.markdown-body p')?.textContent ?? '';
    expect(Array.from(text, (character) => character.codePointAt(0))).toEqual([
        0x80, 0x20, 0xfffd, 0x20, 0xfffd, 0x20, 0x1f600,
    ]);
});

it('decodes entity text exposed after autolink trimming', async () => {
    await renderMarkdown('(https://example.com/a&amp;)');

    const link = document.querySelector<HTMLAnchorElement>('a');
    expect(link?.textContent).toBe('https://example.com/a');
    expect(document.querySelector('.markdown-body')?.textContent).toBe('(https://example.com/a&)');
});

it('matches goldmark scheme autolink edge cases', async () => {
    await renderMarkdown("__http://test.com/~__\n\nftp://foo.bar.baz.\n\nhttps://github.com/sunday's");

    const links = [...document.querySelectorAll<HTMLAnchorElement>('a')];
    expect(links.map((link) => [link.textContent, link.getAttribute('href')])).toEqual([
        ['http://test.com/', 'http://test.com/'],
        ['ftp://foo.bar.baz', 'ftp://foo.bar.baz'],
        ["https://github.com/sunday's", "https://github.com/sunday's"],
    ]);
    expect(document.querySelector('strong')?.textContent).toBe('http://test.com/~');
});

it('does not link www text in the middle of a word', async () => {
    await renderMarkdown('xwww.example.com a.user@example.com');

    expect(document.querySelector('a[href^="http://xwww"]')).toBeNull();
    expect(document.querySelector<HTMLAnchorElement>('a[href="mailto:a.user@example.com"]')?.textContent).toBe(
        'a.user@example.com',
    );
});

it('matches goldmark email domain edge cases', async () => {
    await renderMarkdown('a.b-c_d@a.b\n\na.b-c_d@a.b.\n\na.b-c_d@a.b-\n\na.b-c_d@a.b_');

    const links = [...document.querySelectorAll<HTMLAnchorElement>('a')];
    expect(links.map((link) => [link.textContent, link.getAttribute('href')])).toEqual([
        ['a.b-c_d@a.b', 'mailto:a.b-c_d@a.b'],
        ['a.b-c_d@a.b', 'mailto:a.b-c_d@a.b'],
    ]);
    const paragraphs = [...document.querySelectorAll<HTMLParagraphElement>('p')];
    expect(paragraphs[2].textContent).toBe('a.b-c_d@a.b-');
    expect(paragraphs[3].textContent).toBe('a.b-c_d@a.b_');
});

it('keeps greater-than inside scheme autolinks and stops at escaped punctuation', async () => {
    await renderMarkdown('https://github.com?q=stars:>1\n\nwww.example.com\\_bar\n\nhttps://example.com\\_foo');

    const links = [...document.querySelectorAll<HTMLAnchorElement>('a')];
    expect(links.map((link) => link.textContent)).toEqual([
        'https://github.com?q=stars:>1',
        'www.example.com',
        'https://example.com',
    ]);
    expect(decodeURIComponent(links[0].getAttribute('href') ?? '')).toBe('https://github.com?q=stars:>1');
    expect(document.querySelector('.markdown-body')?.textContent).toContain('www.example.com_bar');
    expect(document.querySelector('.markdown-body')?.textContent).toContain('https://example.com_foo');
});

it('uses goldmark trigger boundaries for loose autolinks', async () => {
    await renderMarkdown('-www.example.com\n\n(www.example.com)');

    const links = [...document.querySelectorAll<HTMLAnchorElement>('a')];
    expect(links.map((link) => [link.textContent, link.getAttribute('href')])).toEqual([
        ['www.example.com', 'http://www.example.com'],
    ]);
    expect(document.querySelector('.markdown-body')?.textContent).toContain('-www.example.com');
});

it('omits raw html while keeping ordinary text', async () => {
    await renderMarkdown('before <b>bold</b> after\n\n<div>\nhidden\n</div>');

    const body = document.querySelector('.markdown-body');
    expect(body?.textContent).toContain('before bold after');
    expect(body?.textContent).not.toContain('hidden');
    expect(body?.querySelector('b')).toBeNull();
});

it('splits closed script html blocks like goldmark', async () => {
    await renderMarkdown('before\n<script>\nhidden\n</script> tail\nafter\n\nnext');

    const paragraphs = [...document.querySelectorAll<HTMLParagraphElement>('.markdown-body p')];
    expect(paragraphs.map((paragraph) => paragraph.textContent)).toEqual(['before', 'after', 'next']);
    expect(document.querySelector('.markdown-body')?.textContent).not.toContain('hidden');
    expect(document.querySelector('.markdown-body')?.textContent).not.toContain('tail');
});

it('omits the rest of the document after an unterminated script html block', async () => {
    await renderMarkdown('before\n<script>\nhidden\nafter\n\nnext');

    const paragraphs = [...document.querySelectorAll<HTMLParagraphElement>('.markdown-body p')];
    expect(paragraphs.map((paragraph) => paragraph.textContent)).toEqual(['before']);
});

it('splits closed comment and pre html blocks like goldmark', async () => {
    await renderMarkdown('before\n<!-- hidden -->\nafter\n\nnext\n\npre\n<pre>hidden</pre>\npost');

    const paragraphs = [...document.querySelectorAll<HTMLParagraphElement>('.markdown-body p')];
    expect(paragraphs.map((paragraph) => paragraph.textContent)).toEqual(['before', 'after', 'next', 'pre', 'post']);
    expect(document.querySelector('.markdown-body')?.textContent).not.toContain('hidden');
});

it('splits processing instruction declaration and cdata html blocks like goldmark', async () => {
    await renderMarkdown(
        'before\n<?php\nhidden\n?>\nafter\n\ndeclaration\n<!DOCTYPE html>\nafter declaration\n\ncdata\n<![CDATA[\nhidden\n]]>\nafter cdata',
    );

    const paragraphs = [...document.querySelectorAll<HTMLParagraphElement>('.markdown-body p')];
    expect(paragraphs.map((paragraph) => paragraph.textContent)).toEqual([
        'before',
        'after',
        'declaration',
        'after declaration',
        'cdata',
        'after cdata',
    ]);
    expect(document.querySelector('.markdown-body')?.textContent).not.toContain('hidden');
});

it('omits type-6 html blocks that interrupt a paragraph', async () => {
    await renderMarkdown('before\n<div>\nhidden\nafter\n\nnext');

    const body = document.querySelector('.markdown-body');
    expect(body?.textContent).toContain('before');
    expect(body?.textContent).toContain('next');
    expect(body?.textContent).not.toContain('hidden');
    expect(body?.textContent).not.toContain('after');
    expect(body?.querySelector('br')).toBeNull();
});

it('keeps inline html line contents that goldmark does not treat as a block', async () => {
    await renderMarkdown('before\n<span>\nhidden\n\nafter');

    const body = document.querySelector('.markdown-body');
    expect(body?.textContent).toContain('before');
    expect(body?.textContent).toContain('hidden');
    expect(body?.textContent).toContain('after');
});

it('neutralizes dangerous link schemes with goldmark-like empty link nodes', async () => {
    await renderMarkdown('[x](javascript:alert(1))\n\n![alt](javascript:evil)\n\n[y](data:text/html,hi)');

    const links = [...document.querySelectorAll<HTMLAnchorElement>('a')];
    expect(links.map((link) => [link.textContent, link.getAttribute('href')])).toEqual([
        ['x', ''],
        ['y', ''],
    ]);
    const image = document.querySelector<HTMLImageElement>('img');
    expect(image?.hasAttribute('src')).toBe(true);
    expect(image?.getAttribute('src')).toBe('');
    expect(image?.getAttribute('alt')).toBe('alt');
    expect(document.documentElement.innerHTML).not.toContain('javascript:alert');
    expect(document.documentElement.innerHTML).not.toContain('zatudan-neutralized-dangerous-url');
});

it('renders github-style alert icons without the extra content wrapper', async () => {
    await renderMarkdown('> [!WARNING]\n> careful');

    const alert = document.querySelector('.markdown-alert-warning');
    const icon = alert?.querySelector('.markdown-alert-title svg');
    expect(icon?.getAttribute('class')).toContain('markdown-icon-warning');
    expect(icon?.getAttribute('aria-hidden')).toBe('true');
    expect(alert?.querySelector(':scope > .markdown-alert-content')).toBeNull();
    expect(alert?.querySelector(':scope > p:not(.markdown-alert-title)')?.textContent).toBe('careful');
});

it('matches the markdown visual reference', async () => {
    await renderMarkdown(
        '**bold** #12 www.example.com\nuser@example.com\n\n| a | b |\n|---|---|\n| 1 | 2 |\n\n> [!WARNING]\n> careful',
    );

    const body = document.querySelector<HTMLElement>('.markdown-body');
    expect(body).not.toBeNull();
    await expect.element(body).toMatchScreenshot('markdown-visual', {
        comparatorName: 'pixelmatch',
        comparatorOptions: { allowedMismatchedPixelRatio: 0.001 },
    });
});
