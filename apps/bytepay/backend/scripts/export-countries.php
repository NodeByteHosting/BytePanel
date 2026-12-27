<?php

$out = [];
foreach (config('app.countries') as $code => $name) {
    $out[] = [(string) $code, (string) $name];
}

$lines = array_map(fn ($pair) => '    ' . json_encode($pair, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE), $out);
file_put_contents(getenv('EXPORT_TO'), "[\n" . implode(",\n", $lines) . "\n]\n");
