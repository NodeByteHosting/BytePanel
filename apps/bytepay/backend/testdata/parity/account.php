<?php

use App\Models\Setting;
use App\Models\User;
use App\Models\UserSession;
use Illuminate\Support\Facades\Artisan;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

foreach (['Affiliates', 'Discord'] as $extension) {
    Artisan::call('migrate', ['--path' => "extensions/Others/{$extension}/database/migrations", '--force' => true]);
}
Artisan::call('db:seed', ['--class' => 'EmailTemplateSeeder', '--force' => true]);

$global = function (string $key, $value, string $type = 'string', bool $encrypted = false) {
    Setting::updateOrCreate(['key' => $key, 'settingable_type' => null, 'settingable_id' => null], ['value' => $value, 'type' => $type, 'encrypted' => $encrypted]);
};
$global('credits_enabled', '1', 'boolean');
$global('credits_minimum_deposit', '5');
$global('credits_maximum_deposit', '250.5');
$global('captcha', 'turnstile');
$global('captcha_site_key', '0xSITEKEY');
$global('oauth_google', '1', 'boolean');
$global('oauth_github', '0', 'boolean');
$global('oauth_discord', '1', 'boolean');
$global('logo', 'public/logo.png');
$global('logo_dark_cdn_url', 'https://cdn.example/dark.png');
$global('tos', '');
$global('mail_must_verify', '1', 'boolean');
$global('vapid_public_key', str_repeat('P', 88), 'string', true);
$global('vapid_private_key', str_repeat('K', 43), 'string', true);

$extension = function (string $name, string $type, bool $enabled, array $settings, string $morph = 'App\\Models\\Extension') {
    $id = DB::table('extensions')->insertGetId(['name' => $name, 'extension' => $name, 'type' => $type, 'enabled' => $enabled, 'created_at' => now(), 'updated_at' => now()]);
    foreach ($settings as $key => [$value, $encrypted]) {
        Setting::create(['key' => $key, 'value' => $value, 'type' => 'string', 'encrypted' => $encrypted, 'settingable_type' => $morph, 'settingable_id' => $id]);
    }

    return $id;
};
$extension('Affiliates', 'other', true, ['type' => ['custom', false], 'default_reward' => ['12.5', false], 'cookie_max_age' => ['30.9', false]]);
$extension('Discord', 'other', true, ['application_id' => ['123456', false], 'client_secret' => ['shh', true]]);
$extension('FraudLabsPro', 'other', true, ['api_key' => ['flp-key', true], 'device_validation' => ['yes', false]]);
$extension('Knowledgebase', 'other', true, []);
$extension('Announcements', 'other', false, []);
$extension('PayPal', 'gateway', false, ['paypal_support_billing_agreements' => ['1', false]], 'App\\Models\\Gateway');
$extension('Mollie', 'gateway', true, []);

DB::table('looking_glass_locations')->insert([
    ['name' => 'London', 'country_code' => 'GB', 'ping_url' => 'https://lg.example/ping', 'enabled' => true, 'sort' => 1, 'created_at' => now(), 'updated_at' => now()],
    ['name' => 'Hidden', 'country_code' => 'DE', 'ping_url' => null, 'enabled' => true, 'sort' => 0, 'created_at' => now(), 'updated_at' => now()],
]);

$customer = User::where('email', 'Ada.Lovelace@Example.com')->firstOrFail();
$admin = User::where('email', 'grace@example.com')->firstOrFail();

DB::table('custom_properties')->where('key', 'vat')->update(['non_editable' => true, 'allowed_values' => json_encode(['GB123', 'DE456']), 'description' => 'Tax number']);
DB::table('custom_properties')->where('key', 'city')->update(['non_editable' => true, 'required' => true]);
DB::table('custom_properties')->insert(['name' => 'Phone', 'key' => 'phone', 'type' => 'string', 'model' => User::class, 'non_editable' => true, 'required' => false, 'show_on_invoice' => false]);
DB::table('custom_properties')->insert(['name' => 'Service note', 'key' => 'note', 'type' => 'string', 'model' => 'App\\Models\\Service', 'non_editable' => false, 'required' => false, 'show_on_invoice' => false]);

foreach ([['GBP', '12.50'], ['EUR', '0.00'], ['USD', '3.10'], ['SEK', '-1.00']] as [$code, $amount]) {
    DB::table('credits')->insert(['user_id' => $customer->id, 'currency_code' => $code, 'amount' => $amount, 'created_at' => now(), 'updated_at' => now()]);
}

foreach ([['open', $customer], ['closed', $customer], ['replied', $customer], ['open', $admin]] as [$status, $user]) {
    DB::table('tickets')->insert(['subject' => "Ticket {$status}", 'status' => $status, 'priority' => 'normal', 'user_id' => $user->id, 'created_at' => now(), 'updated_at' => now()]);
}

$agents = [
    'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36',
    'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1',
    'Mozilla/5.0 (X11; Linux x86_64; rv:128.0) Gecko/20100101 Firefox/128.0',
    null,
];
foreach ($agents as $i => $agent) {
    UserSession::create([
        'user_id' => $customer->id,
        'token_hash' => $i === 2 ? null : hash('sha256', 'extra-session-' . $i),
        'ip_address' => $i === 3 ? null : "198.51.100.{$i}",
        'user_agent' => $agent,
        'last_activity' => now()->subMinutes(10 * ($i + 1)),
        'expires_at' => $i === 1 ? now()->addDay() : null,
    ]);
}
UserSession::create(['user_id' => $customer->id, 'token_hash' => hash('sha256', 'stale'), 'ip_address' => '1.1.1.1', 'user_agent' => 'old', 'last_activity' => now()->subDays(2), 'expires_at' => null]);

$templates = DB::table('notification_templates')->orderBy('id')->pluck('id', 'key');
$first = $templates->values()->take(3);
foreach ($first as $i => $templateId) {
    DB::table('notification_preferences')->insert(['user_id' => $customer->id, 'notification_template_id' => $templateId, 'mail_enabled' => $i !== 1, 'in_app_enabled' => $i === 1, 'created_at' => now(), 'updated_at' => now()]);
}
DB::table('notification_templates')->where('id', $templates->values()->get(3))->update(['mail_enabled' => 'never', 'in_app_enabled' => 'choice_off']);
DB::table('notification_templates')->where('id', $templates->values()->get(4))->update(['mail_enabled' => 'force', 'in_app_enabled' => 'force']);
DB::table('notification_templates')->where('id', $templates->values()->get(5))->update(['enabled' => false]);

DB::table('notification_subscriptions')->insert(['user_id' => $customer->id, 'endpoint' => 'https://push.example/1', 'p256dh_key' => 'k', 'auth_key' => 'a', 'created_at' => now(), 'updated_at' => now()]);

$affiliate = DB::table('ext_affiliates')->insertGetId(['user_id' => $customer->id, 'code' => 'ADA10', 'enabled' => true, 'reward' => null, 'visitors' => 42, 'signups' => 3, 'created_at' => now(), 'updated_at' => now()]);
$orders = [];
foreach ([1, 2, 3] as $i) {
    $orders[] = $orderId = DB::table('orders')->insertGetId(['user_id' => $admin->id, 'currency_code' => 'GBP', 'created_at' => now()->subDays($i), 'updated_at' => now()]);
    DB::table('ext_affiliate_orders')->insert(['affiliate_id' => $affiliate, 'order_id' => $orderId]);
}
$adminService = DB::table('services')->where('user_id', $admin->id)->value('id');
DB::table('services')->where('id', $adminService)->update(['order_id' => $orders[0]]);
foreach ([['paid', 'GBP', 19.99], ['paid', 'EUR', 5.555], ['pending', 'GBP', 100]] as [$status, $currency, $price]) {
    $invoiceId = DB::table('invoices')->insertGetId(['user_id' => $admin->id, 'status' => $status, 'currency_code' => $currency, 'created_at' => now(), 'updated_at' => now()]);
    DB::table('invoice_items')->insert(['invoice_id' => $invoiceId, 'description' => 'Referral', 'price' => $price, 'quantity' => 2, 'reference_type' => 'App\\Models\\Service', 'reference_id' => $adminService, 'created_at' => now(), 'updated_at' => now()]);
}

DB::table('ext_discord_users')->insert(['user_id' => $customer->id, 'discord_id' => '998877', 'discord_username' => 'ada', 'discord_avatar' => 'abc123', 'created_at' => now(), 'updated_at' => now()]);

$creditInvoice = DB::table('invoices')->insertGetId(['user_id' => $customer->id, 'status' => 'pending', 'currency_code' => 'GBP', 'created_at' => now(), 'updated_at' => now()]);
DB::table('invoice_items')->insert(['invoice_id' => $creditInvoice, 'description' => 'Credit', 'price' => 10, 'quantity' => 1, 'reference_type' => 'App\\Models\\Credit', 'reference_id' => 1, 'created_at' => now(), 'updated_at' => now()]);

echo 'seeded account pages';
