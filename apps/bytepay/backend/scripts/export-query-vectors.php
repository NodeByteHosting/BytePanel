<?php

$inputs = [
    '',
    'a=1&b=2',
    'a=1&a=2',
    'a[]=1&a[]=2&a[5]=x&a[]=y',
    'a[b][c]=1&a[b][d]=2&a[b]=3',
    'a=1&a[x]=2',
    'first.name=Jo&last name=Do&x.y[z.w]=1',
    'a[b=1&c[=2&d]=3',
    '  lead=1&=skip&noval&empty=&space=%20%20&plus=a+b',
    'q=%E2%9C%93+%26+%3D&tilde=~&star=*&utf=caf%C3%A9',
    'bad=%zz%4&pct=100%25',
    'password=%20keep%20&nested[password]=%20trim%20&password_confirmation=+x+',
    'a[0]=x&a[01]=y&a[-1]=z&a[-0]=w&a[]=v',
    'a[b][]=1&a[b][]=2&a[][c]=3',
    'redirect=https%3A%2F%2Fexample.com%2F%3Fa%3D1%26b%3D2',
    'a[b]c=1&d[e][f]g[h]=2',
    'k%5Bx%5D=1&k[y]=2',
    '0=zero&1=one&x=y',
    'state=abc&code=def&scope=read+write',
];

$out = [];
foreach ($inputs as $raw) {
    parse_str($raw, $parsed);
    $clean = function (array $data, string $prefix = '') use (&$clean) {
        foreach ($data as $key => $value) {
            $path = $prefix === '' ? (string) $key : $prefix . '.' . $key;
            if (is_array($value)) {
                $data[$key] = $clean($value, $path);
                continue;
            }
            if (!in_array($path, ['current_password', 'password', 'password_confirmation'], true)) {
                $value = Illuminate\Support\Str::trim($value);
            }
            $data[$key] = $value === '' ? null : $value;
        }

        return $data;
    };
    $out[] = ['raw' => $raw, 'parsed' => http_build_query($parsed), 'cleaned' => http_build_query($clean($parsed))];
}

file_put_contents(getenv('EXPORT_TO'), json_encode($out, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE) . "\n");
