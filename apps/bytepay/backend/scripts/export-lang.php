<?php

$out = [];
foreach (glob(lang_path('*'), GLOB_ONLYDIR) as $dir) {
    $locale = basename($dir);
    foreach (glob($dir . '/*.php') as $file) {
        $out[$locale][basename($file, '.php')] = require $file;
    }
}
foreach (glob(lang_path('*.json')) as $file) {
    $out[basename($file, '.json')]['_json'] = json_decode(file_get_contents($file), true);
}
ksort($out);

file_put_contents(getenv('EXPORT_TO'), json_encode($out, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE) . "\n");
