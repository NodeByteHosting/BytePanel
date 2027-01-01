<?php

require getcwd() . '/vendor/autoload.php';
$app = require getcwd() . '/bootstrap/app.php';
$app->make(Illuminate\Contracts\Console\Kernel::class)->bootstrap();

$values = [
    'missing' => ['present' => false],
    'null' => ['value' => null],
    'blank' => ['value' => '   '],
    'word' => ['value' => 'Hello'],
    'lower' => ['value' => 'hello'],
    'accents' => ['value' => 'Café'],
    'dash' => ['value' => 'my-name_1'],
    'digits' => ['value' => '01234'],
    'int' => ['value' => 42],
    'neg' => ['value' => -7],
    'float' => ['value' => 4.5],
    'numstr' => ['value' => ' 12 '],
    'exp' => ['value' => '1e3'],
    'true' => ['value' => true],
    'false' => ['value' => false],
    'one' => ['value' => '1'],
    'list' => ['value' => ['a', 'b']],
    'empty_list' => ['value' => []],
    'email' => ['value' => 'ada@example.com'],
    'bad_email' => ['value' => 'ada@'],
    'url' => ['value' => 'https://example.com/x?y=1'],
    'ftp' => ['value' => 'ftp://example.com'],
    'uuid' => ['value' => '9a1b2c3d-1111-4222-8333-444455556666'],
    'ulid' => ['value' => '01HZY8K3J9V7Q2W4E6R8T0Y2U4'],
    'ipv4' => ['value' => '203.0.113.7'],
    'ipv6' => ['value' => '2001:db8::1'],
    'json' => ['value' => '{"a":1}'],
    'vat' => ['value' => 'NL123456789B01'],
    'long' => ['value' => str_repeat('x', 300)],
    'phone' => ['value' => '+31 6 1234 5678'],
];

$rules = [
    'required|string|max:10',
    'nullable|string|min:3',
    'required|alpha',
    'nullable|alpha:ascii',
    'nullable|alpha_num',
    'nullable|alpha_dash',
    'nullable|numeric|min:5|max:40',
    'nullable|integer',
    'nullable|integer|between:1,10',
    'nullable|boolean',
    'nullable|digits:5',
    'nullable|digits_between:2,4',
    'nullable|email',
    'nullable|url',
    'nullable|url:https',
    'nullable|in:hello,Hello,42',
    'nullable|not_in:hello,1',
    'nullable|regex:/^[A-Z]{2}[0-9A-Z]{8,12}$/',
    'nullable|not_regex:/[0-9]/',
    'nullable|regex:/^\+?[0-9 ]{6,20}$/',
    'nullable|starts_with:He,NL',
    'nullable|ends_with:lo,01',
    'nullable|lowercase',
    'nullable|uppercase',
    'nullable|uuid',
    'nullable|ulid',
    'nullable|ip',
    'nullable|ipv4',
    'nullable|ipv6',
    'nullable|json',
    'nullable|size:5',
    'nullable|array|max:1',
    'nullable|bail|string|min:20|alpha',
    'required|String|Max:3',
    'required|',
    'nullable|min:2|numeric',
];

$out = [];
foreach ($rules as $rule) {
    foreach ($values as $name => $case) {
        $present = $case['present'] ?? true;
        $data = $present ? ['properties' => ['k' => $case['value']]] : ['properties' => []];
        $validator = Validator::make($data, ['properties.k' => $rule], [], ['properties.k' => 'Tax ID']);
        try {
            $errors = $validator->errors()->get('properties.k');
            $exception = false;
        } catch (Throwable $e) {
            $errors = [];
            $exception = true;
        }
        $out[] = [
            'case' => $name,
            'rules' => $rule,
            'present' => $present,
            'value' => $present ? $case['value'] : null,
            'errors' => $errors,
            'exception' => $exception,
        ];
    }
}

file_put_contents(getenv('EXPORT_TO'), json_encode($out, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_PRESERVE_ZERO_FRACTION) . "\n");
