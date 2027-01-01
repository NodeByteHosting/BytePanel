<?php

use App\Helpers\ExtensionHelper;

$text = fn ($v) => is_object($v) && method_exists($v, '__toString') ? (string) $v : (is_scalar($v) ? (string) $v : null);

$options = function ($options) {
    if ($options instanceof Closure) {
        return ['closure' => true];
    }
    $options = (array) $options;
    $sequential = array_keys($options) === range(0, count($options) - 1);
    $pairs = [];
    foreach ($options as $key => $label) {
        $pairs[] = [(string) $key, is_object($label) && method_exists($label, '__toString') ? (string) $label : $label];
    }

    return ['sequential' => $sequential, 'pairs' => $pairs];
};

$flag = fn ($value) => $value instanceof Closure ? ['closure' => true] : (bool) $value;

$hooks = ['enabled', 'disabled', 'updated', 'installed', 'uninstalled', 'testConfig'];
$out = [];
foreach (['gateway', 'server', 'other'] as $type) {
    foreach (ExtensionHelper::getExtensions($type) as $extension) {
        $name = $extension['name'];
        $meta = $extension['meta'] ?? null;
        $entry = [
            'type' => $type,
            'kind' => $extension['type'] ?? $type,
            'name' => $name,
            'meta' => $meta ? ['name' => $meta->name ?: null, 'description' => $meta->description ?: null, 'version' => $meta->version ?: null, 'author' => $meta->author ?: null, 'url' => $meta->url ?: null, 'icon' => $meta->icon ?: null] : null,
            'hooks' => [],
            'fields' => [],
        ];
        $instance = ExtensionHelper::getExtension($type === 'other' ? ($extension['type'] ?? 'other') : $type, $name, []);
        $reflection = new ReflectionClass($instance);
        foreach ($hooks as $hook) {
            if ($reflection->hasMethod($hook)) {
                $entry['hooks'][] = $hook;
            }
        }
        foreach ($instance->getConfig([]) as $field) {
            if (!is_array($field) || !isset($field['name'], $field['type'])) {
                continue;
            }
            $f = ['name' => (string) $field['name'], 'type' => (string) $field['type'], 'label' => $text($field['label'] ?? null) ?? (string) $field['name']];
            foreach (['description', 'placeholder', 'prefix', 'suffix', 'database_type'] as $key) {
                if (isset($field[$key]) && $text($field[$key]) !== null) {
                    $f[$key] = $text($field[$key]);
                }
            }
            foreach (['multiple', 'live', 'encrypted'] as $key) {
                if (isset($field[$key])) {
                    $f[$key] = (bool) $field[$key];
                }
            }
            foreach (['required', 'disabled'] as $key) {
                if (array_key_exists($key, $field)) {
                    $f[$key] = $flag($field[$key]);
                }
            }
            if (array_key_exists('default', $field)) {
                $f['default'] = $field['default'] instanceof Closure ? null : $field['default'];
            }
            if (array_key_exists('options', $field)) {
                $f['options'] = $options($field['options']);
            }
            if (isset($field['validation']) && !($field['validation'] instanceof Closure)) {
                $f['validation'] = $field['validation'];
            }
            $entry['fields'][] = $f;
        }
        $out[] = $entry;
    }
}

file_put_contents(getenv('EXPORT_TO'), json_encode($out, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_PRESERVE_ZERO_FRACTION) . "\n");
