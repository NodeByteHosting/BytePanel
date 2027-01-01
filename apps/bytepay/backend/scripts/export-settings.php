<?php

use App\Classes\Settings;

$options = function ($options) {
    if ($options instanceof Closure) {
        return ['closure' => true];
    }
    $options = (array) $options;
    $sequential = array_keys($options) === range(0, count($options) - 1);
    $pairs = [];
    foreach ($options as $key => $label) {
        $pairs[] = [(string) $key, $label];
    }

    return ['sequential' => $sequential, 'pairs' => $pairs];
};

$flag = fn ($value) => $value instanceof Closure ? ['closure' => true] : (bool) $value;

$groups = [];
foreach (Settings::settings() as $key => $fields) {
    $list = [];
    foreach ($fields as $field) {
        if (!is_array($field) || !isset($field['name'], $field['type'])) {
            continue;
        }
        $entry = [
            'name' => (string) $field['name'],
            'type' => (string) $field['type'],
            'label' => (string) ($field['label'] ?? $field['name']),
        ];
        foreach (['description', 'placeholder', 'prefix', 'suffix', 'database_type'] as $text) {
            if (isset($field[$text])) {
                $entry[$text] = (string) $field[$text];
            }
        }
        foreach (['multiple', 'live', 'encrypted'] as $bool) {
            if (isset($field[$bool])) {
                $entry[$bool] = (bool) $field[$bool];
            }
        }
        foreach (['required', 'disabled'] as $name) {
            if (array_key_exists($name, $field)) {
                $entry[$name] = $flag($field[$name]);
            }
        }
        if (array_key_exists('default', $field)) {
            $entry['default'] = $field['default'];
        }
        if (array_key_exists('options', $field)) {
            $entry['options'] = $field['name'] === 'default_currency' ? ['currencies' => true] : $options($field['options']);
        }
        if (isset($field['validation'])) {
            $entry['validation'] = $field['validation'];
        }
        $list[] = $entry;
    }
    $groups[] = ['key' => (string) $key, 'headline' => Illuminate\Support\Str::headline($key), 'fields' => $list];
}

file_put_contents(getenv('EXPORT_TO'), json_encode($groups, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_PRESERVE_ZERO_FRACTION) . "\n");
