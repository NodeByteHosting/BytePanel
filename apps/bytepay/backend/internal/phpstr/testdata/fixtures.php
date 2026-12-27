<?php

use App\Http\Controllers\Api\Client\ContentController;
use Illuminate\Support\Str;

$tags = [
    '', 'plain', '<p>para</p>', '<b>bold</b> & <i>it</i>', 'a < b and c > d', 'a <b', 'x<y', '1 <2', '<<b>>', '<a href="x>y">link</a>',
    "<a title='it\"s'>q</a>", '<!-- comment --> after', '<!-- a > b --> c', '<!DOCTYPE html><p>d</p>', '<?php echo 1; ?> after', '<?xml version="1.0"?><r>x</r>',
    '<script>alert("<b>")</script>', 'unclosed <div class="a', 'text > more', '<br/>line<br />', "<p\nclass='x'>multi</p>", '<!---->x', '<! weird > y',
    '< p>not a tag</p>', "tab<\tx>", 'a<!b>c', '<img src="a.png" alt="<>">', 'nested <a <b>> text', '"quoted" <span>\'single\'</span>',
];

$entities = [
    '&amp; &lt; &gt; &quot; &#039; &apos;', '&copy;&reg;&trade;&euro;&hellip;', '&nbsp;x&nbsp;', '&#65;&#x41;&#X41;&#0;&#1;&#127;&#128;&#160;',
    '&#xD800;&#x10FFFF;&#x110000;&#xFFFE;&#xFDD0;', '&amp', '&amp;amp;', '&bogus; &Amp; &AMP;', '&#;&#x;&#12a;', '&#9;&#10;&#13;', '&lang;&rang;&loz;&spades;',
    '&#65', '&#x1F600;', '&szlig;&Uuml;&ouml;', 'no entities',
];

$contents = [
    '', 'Short text', str_repeat('word ', 60), "# Title\n\nSome **bold** text with a [link](https://x.example) and more words to pad the summary out.",
    '<p>HTML &amp; entities &nbsp; here</p>', "Lines\n\n\nwith   lots\t\tof    space", str_repeat('長', 100), str_repeat('é', 170), str_repeat('🚀', 90),
    "Ends with space " . str_repeat('a', 150) . '    tail', '<p>' . str_repeat('x', 159) . '</p>', '<p>' . str_repeat('x', 160) . '</p>', '<p>' . str_repeat('x', 161) . '</p>',
    "\u{00A0}\u{2003}padded\u{3000}text\u{FEFF}", "Zero\u{200B}width", 'a<b>b</b>c', '<ul><li>one</li><li>two</li></ul>', 'Tom & Jerry &lt;3', "Mixed 漢字 and ascii " . str_repeat('ab', 80),
];

$excerpt = new ReflectionMethod(ContentController::class, 'excerpt');
$controller = app(ContentController::class);

$table = [];
foreach (get_html_translation_table(HTML_ENTITIES, ENT_QUOTES | ENT_HTML401, 'UTF-8') as $char => $entity) {
    $table[$entity] = $char;
}

$headlines = [
    'new_invoice_created', 'invoice_paid', 'email_verification', 'viewAny', 'EmailNotificationSent', 'tax_rates', 'oauth_clients',
    'billing-agreements', 'already Spaced words', 'server_2fa_code', 'a.b_c', "it's_ok", 'HTTPRequest', 'snake__double', 'x_0_y', '',
    'émile_über', 'ßtrasse', 'API_key', 'knowledgebase.categories', 'with  two  spaces', 'mixed-dash_and space',
];

$out = [
    'headline' => array_map(fn ($s) => ['input' => $s, 'output' => Str::headline($s)], $headlines),
    'entities' => $table,
    'strip_tags' => array_map(fn ($s) => ['input' => $s, 'output' => strip_tags($s)], $tags),
    'decode' => array_map(fn ($s) => ['input' => $s, 'output' => html_entity_decode($s)], $entities),
    'squish' => array_map(fn ($s) => ['input' => $s, 'output' => Str::squish($s)], array_merge($contents, ["  a \u{3164} b \u{1160} c  "])),
    'limit' => array_merge(...array_map(fn ($s) => array_map(fn ($n) => ['input' => $s, 'limit' => $n, 'output' => Str::limit($s, $n)], [5, 10, 160]), $contents)),
    'excerpt' => array_merge(...array_map(fn ($s) => array_map(fn ($n) => ['input' => $s, 'limit' => $n, 'output' => $excerpt->invoke($controller, $s, $n)], [10, 160, 200]), $contents)),
];

file_put_contents(getenv('EXPORT_TO'), json_encode($out, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_INVALID_UTF8_SUBSTITUTE) . "\n");
