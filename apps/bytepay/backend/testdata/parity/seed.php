<?php

use App\Models\Notification;
use App\Models\Role;
use App\Models\Setting;
use App\Models\User;
use App\Models\UserSession;
use Illuminate\Support\Facades\Schema;

Setting::updateOrCreate(['key' => 'timezone', 'settingable_type' => null, 'settingable_id' => null], ['value' => 'Europe/London', 'type' => 'string']);
Setting::updateOrCreate(['key' => 'gravatar_default', 'settingable_type' => null, 'settingable_id' => null], ['value' => 'identicon', 'type' => 'string']);
date_default_timezone_set('Europe/London');

$customer = User::create(['first_name' => 'Ada', 'last_name' => 'Lovelace', 'email' => 'Ada.Lovelace@Example.com', 'password' => bcrypt('secret-password')]);
$customer->properties()->create(['key' => 'country', 'name' => 'Country', 'value' => 'United Kingdom']);
$customer->properties()->create(['key' => 'address', 'name' => 'Address', 'value' => '1 Analytical Way']);

$role = Role::create(['name' => 'Owner', 'permissions' => ['*']]);
$admin = User::create(['first_name' => 'Grace', 'last_name' => 'Hopper', 'email' => 'grace@example.com', 'password' => bcrypt('secret-password')]);
$admin->forceFill(['role_id' => $role->id, 'email_verified_at' => now(), 'tfa_secret' => 'JBSWY3DPEHPK3PXP'])->save();

$sessions = [
    ['user' => $customer, 'token' => 'parity-customer-token', 'expires_at' => null, 'last_activity' => now()],
    ['user' => $admin, 'token' => 'parity-admin-token', 'expires_at' => now()->addDays(30), 'last_activity' => now()->subDays(3)],
    ['user' => $customer, 'token' => 'parity-expired-token', 'expires_at' => null, 'last_activity' => now()->subHours(5)],
];
foreach ($sessions as $s) {
    UserSession::create([
        'user_id' => $s['user']->id,
        'token_hash' => hash('sha256', $s['token']),
        'ip_address' => '203.0.113.9',
        'user_agent' => 'parity',
        'last_activity' => $s['last_activity'],
        'expires_at' => $s['expires_at'],
    ]);
}

$app = rtrim((string) config('app.url'), '/');
$links = [
    $app . '/invoices/12?pay=1',
    $app . '/admin/services/4',
    'https://status.nodebyte.host/incident/1',
    '/services/7',
    'javascript:alert(1)',
    null,
    '//evil.example/x',
    $app,
];
foreach ($links as $i => $url) {
    Notification::withoutEvents(fn () => (new Notification)->forceFill([
        'user_id' => $customer->id,
        'title' => "Notice {$i}",
        'body' => "Body {$i} with £ and ✓",
        'url' => $url,
        'read_at' => $i % 3 === 0 ? now() : null,
        'show_in_app' => true,
        'show_as_push' => false,
    ])->save());
}
Notification::withoutEvents(fn () => (new Notification)->forceFill(['user_id' => $customer->id, 'title' => 'Hidden', 'body' => 'Not in app', 'show_in_app' => false, 'show_as_push' => true])->save());

echo 'seeded accounts; discord table ' . (Schema::hasTable('ext_discord_users') ? 'present' : 'absent');
