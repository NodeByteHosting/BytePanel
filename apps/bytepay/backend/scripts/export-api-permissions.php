<?php

use App\Helpers\ExtensionHelper;
use Illuminate\Support\Arr;
use Illuminate\Support\Facades\Event;
use Illuminate\Support\Str;

$pairs = fn (array $permissions) => collect($permissions)->filter(fn ($label) => is_string($label))->map(fn ($label, $key) => [(string) $key, $label])->values()->all();

$out = [
    'config' => $pairs(Arr::dot(config('permissions.api', []))),
    'extensions' => [],
    'headlines' => [],
];

foreach (glob(base_path('extensions/Others/*'), GLOB_ONLYDIR) as $dir) {
    $name = basename($dir);
    Event::forget('api.permissions');
    try {
        ExtensionHelper::getExtension('other', $name, [])->boot();
    } catch (Throwable $e) {
    }
    $results = array_filter(Event::dispatch('api.permissions', []), 'is_array');
    if ($results) {
        $out['extensions'][$name] = $pairs(Arr::dot(array_merge_recursive(...$results)));
    }
}

$keys = array_merge(array_column($out['config'], 0), ...array_map(fn ($list) => array_column($list, 0), array_values($out['extensions'])));
foreach ($keys as $key) {
    $group = collect(explode('.', $key))->slice(-2, 1)->first() ?? $key;
    $out['headlines'][$group] = Str::headline($group);
}

file_put_contents(getenv('EXPORT_TO'), json_encode($out, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE) . "\n");
