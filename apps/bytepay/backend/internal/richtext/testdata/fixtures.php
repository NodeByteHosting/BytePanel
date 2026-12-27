<?php

use App\Helpers\RichContent;
use Illuminate\Support\Str;

$samples = [
    null,
    '',
    "   \n\t ",
    'Plain text',
    '  Leading and trailing spaces  ',
    '<p>Already HTML</p>',
    "  <div class=\"x\">\n**not markdown**\n</div>",
    '<!-- comment --> then text',
    '<br> starts with a void tag',
    '4 GB RAM · 2 vCores / 50 GB NVMe',
    "# Heading 1\n## Heading 2\n### Heading 3\n#### H4\n##### H5\n###### H6",
    "Heading\n=======\n\nSub\n---",
    "**bold** and *italic* and ***both*** and __under__ and _em_",
    "~~strike~~ and ~single~",
    "- 4 GB RAM\n- 50 GB SSD\n- 1 Gbps port",
    "* star\n* list\n\n+ plus\n+ list",
    "1. one\n2. two\n3. three",
    "3. starts at three\n4. four",
    "- parent\n  - child\n    - grandchild\n- second",
    "- [ ] todo\n- [x] done\n- [X] upper",
    "1. ordered\n   - mixed\n2. again",
    "- loose\n\n- list",
    "Line one\nLine two",
    "Hard break  \nnext line",
    "Backslash break\\\nnext",
    "Paragraph one\n\nParagraph two",
    "> quote\n> continues\n>\n> > nested",
    "`inline code` and ``double `tick` code``",
    "```\nfenced code\n<b>raw</b>\n```",
    "```php\necho \"hi\";\n```",
    "~~~js\nconst a = 1 < 2;\n~~~",
    "    indented code\n    block",
    "[link](https://nodebyte.host) and [rel](/store) and [title](https://a.example \"The title\")",
    "[js](javascript:alert(1)) [vb](vbscript:x) [data](data:text/html,x) [file](file:///etc/passwd)",
    "![image](https://cdn.example/a.png \"Pic\") and ![bad](javascript:alert(1))",
    "<https://autolink.example/path?a=1&b=2> and <mailto:hi@example.com> and <hi@example.com>",
    "Bare www.nodebyte.host and https://nodebyte.host/path. and http://x.example/a_(b)",
    "Email me at support@nodebyte.host please",
    "[ref link][1]\n\n[1]: https://ref.example",
    "| Plan | RAM | Price |\n|:-----|:---:|------:|\n| Lite | 2 GB | £2.50 |\n| Plus | 8 GB | £15 |",
    "| a | b |\n|---|---|\n| only one |",
    "| escaped \\| pipe | b |\n| --- | --- |\n| `c|d` | e |",
    "---\n\n***\n\n___",
    "Quotes \"double\" and 'single' & ampersand < less > greater",
    "Entities &copy; &amp; &#169; &#x1F600; &nbsp; &bogus;",
    "Unicode ✓ £ € 🚀 ünïcödé",
    "Escapes \\*not em\\* \\_ \\# \\[x\\]",
    "Inline <span class=\"tag\">html</span> and <b>bold</b>",
    "Text\n\n<script>alert(1)</script>\n\nafter",
    "Inline <script>x</script> and <iframe src=\"x\"></iframe> <title>t</title> <textarea>t</textarea> <style>s</style> <xmp>x</xmp> <noembed>n</noembed> <noframes>n</noframes> <plaintext>p",
    "<div>\nblock html\n</div>\n\n*after*",
    "Footnote-ish[^1]\n\n[^1]: not supported",
    "*unclosed emphasis and **mixed*",
    "snake_case_word and 2*3*4",
    "Trailing backslash \\",
    "Tab\tseparated\tvalues",
    "Line with <br> tag inside",
    "1) paren list\n2) second",
    "- item\n\n      code in list",
    "Setext after list\n- a\n- b\nText",
    "<p>HTML</p> start but **md** after",
    "Some *emphasis*\n\n<!-- hidden -->\n\nmore",
    "Hello world  ",
    "a  \n",
    "Combined: **[bold link](https://x.example)** and *`code em`*",
    "https://www.example.com/very/long/path?query=string&with=params#fragment",
    "Ends with url https://example.com.",
    "www.example.com/path) and (www.example.com)",
];

$cases = [];
foreach ($samples as $sample) {
    $cases[] = ['input' => $sample, 'html' => RichContent::toHtml($sample)];
}

$ticket = [];
foreach (array_merge(array_filter($samples, 'is_string'), ["Hi\nthere\nfriend", "<b>bold</b>\n<script>x</script>", "Line\r\nwindows", "  indented\n    code", "a\n\nb\nc", "<!-- c -->\n<div>block</div>", "x <span onclick=\"y\">z</span>"]) as $sample) {
    $ticket[] = ['input' => $sample, 'html' => (string) Str::markdown($sample, [
        'html_input' => 'escape',
        'allow_unsafe_links' => false,
        'renderer' => ['soft_break' => '<br>'],
    ])];
}

file_put_contents(getenv('TICKET_EXPORT_TO'), json_encode($ticket, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE) . "\n");
file_put_contents(getenv('EXPORT_TO'), json_encode($cases, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE) . "\n");
