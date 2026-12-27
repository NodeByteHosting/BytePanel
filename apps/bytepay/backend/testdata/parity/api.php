<?php

use Illuminate\Support\Arr;
use Illuminate\Support\Facades\DB;

$all = array_keys(array_filter(Arr::dot(config('permissions.api', [])), 'is_string'));
$key = function (string $token, string $name, array $permissions, string $type = 'admin', bool $enabled = true, ?array $ips = null) {
    DB::table('api_keys')->insert([
        'name' => $name, 'token' => hash('sha256', $token), 'type' => $type, 'enabled' => $enabled,
        'permissions' => json_encode($permissions), 'ip_addresses' => $ips === null ? null : json_encode($ips),
        'created_at' => now(), 'updated_at' => now(),
    ]);
};
$key('PAYMparityfull', 'Full access', $all);
$key('PAYMparityread', 'Read users and invoices', ['admin.users.view', 'admin.invoices.view']);
$key('PAYMparitydisabled', 'Disabled', $all, enabled: false);
$key('PAYMparityip', 'Other network', $all, ips: ['10.9.9.9']);
$key('PAYMparityclient', 'Client key', $all, type: 'client');
$key('PAYMparitynoroles', 'No roles', array_values(array_diff($all, ['admin.roles.update'])));

echo 'seeded api';
