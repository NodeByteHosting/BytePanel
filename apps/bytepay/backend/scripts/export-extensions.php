<?php

use App\Helpers\ExtensionHelper;

$hooks = ['getConfig', 'testConfig', 'enabled', 'disabled', 'updated', 'installed', 'uninstalled', 'boot', 'getProductConfig', 'getCheckoutConfig', 'getActions', 'createServer', 'suspendServer', 'unsuspendServer', 'terminateServer', 'upgradeServer', 'pay', 'canUseGateway', 'supportsBillingAgreements', 'refund', 'upgrade'];

$encode = function ($value) use (&$encode) {
    if ($value instanceof Closure) {
        return ['__closure' => true];
    }
    if (is_object($value)) {
        return ['__object' => get_class($value)];
    }
    if (is_array($value)) {
        return array_map($encode, $value);
    }

    return $value;
};

$out = [];
foreach (['gateway', 'server', 'other'] as $type) {
    foreach (ExtensionHelper::getExtensions($type) as $extension) {
        $name = $extension['name'];
        $entry = ['type' => $type, 'name' => $name, 'meta' => null, 'methods' => [], 'declared' => [], 'config' => null, 'config_error' => null];
        try {
            $instance = ExtensionHelper::getExtension($type, $name, []);
            $reflection = new ReflectionClass($instance);
            foreach ($hooks as $hook) {
                if ($reflection->hasMethod($hook)) {
                    $entry['methods'][] = $hook;
                    if ($reflection->getMethod($hook)->getDeclaringClass()->getName() === $reflection->getName()) {
                        $entry['declared'][] = $hook;
                    }
                }
            }
            $meta = $extension['meta'] ?? null;
            if ($meta) {
                $entry['meta'] = ['name' => $meta->name ?? null, 'description' => $meta->description ?? null, 'version' => $meta->version ?? null, 'author' => $meta->author ?? null, 'url' => $meta->url ?? null, 'icon' => $meta->icon ?? null];
            }
            try {
                $entry['config'] = $encode($instance->getConfig([]));
            } catch (Throwable $e) {
                $entry['config_error'] = get_class($e) . ': ' . $e->getMessage();
            }
        } catch (Throwable $e) {
            $entry['config_error'] = 'load: ' . $e->getMessage();
        }
        $out[] = $entry;
    }
}
$out = ['extensions' => $out, 'installable' => array_map(fn ($e) => ['name' => $e['name'], 'type' => $e['type'] ?? null], ExtensionHelper::getInstallableExtensions())];

file_put_contents(getenv('EXPORT_TO'), json_encode($out, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_PRESERVE_ZERO_FRACTION) . "\n");
