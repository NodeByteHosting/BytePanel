<?php

use App\Models\Role;
use App\Models\User;
use App\Models\UserSession;
use Illuminate\Support\Facades\DB;

$role = Role::create(['name' => 'Support', 'permissions' => ['admin.tickets.viewAny', 'admin.users.viewAny', 'admin.services.viewAny']]);
$support = User::create(['first_name' => 'Sam', 'last_name' => 'Support', 'email' => 'sam@example.com', 'password' => bcrypt('secret-password')]);
$support->forceFill(['role_id' => $role->id, 'email_verified_at' => now()])->save();
UserSession::create(['user_id' => $support->id, 'token_hash' => hash('sha256', 'parity-support-token'), 'ip_address' => '203.0.113.9', 'user_agent' => 'parity', 'last_activity' => now(), 'expires_at' => null]);
Role::create(['name' => 'Auditor', 'permissions' => []]);

$customer = User::where('email', 'Ada.Lovelace@Example.com')->firstOrFail();
$stripe = DB::table('extensions')->where('extension', 'Stripe')->where('type', 'gateway')->value('id');
$invoices = DB::table('invoices')->orderBy('id')->limit(6)->pluck('id', 'currency_code');
foreach ([[1, 'GBP', 40, 1.2, false], [3, 'GBP', 15.5, null, false], [10, 'EUR', 99.99, 2.5, false], [40, 'GBP', 7, 0, false], [50, 'SEK', 100, 0, false], [2, 'GBP', 5, 0, true], [5, 'USD', 12, 0, false]] as [$daysAgo, $currency, $amount, $fee, $credit]) {
    $invoice = DB::table('invoices')->where('currency_code', $currency)->orderBy('id')->value('id');
    DB::table('invoice_transactions')->insert(['invoice_id' => $invoice, 'gateway_id' => $stripe, 'amount' => $amount, 'fee' => $fee, 'status' => 'succeeded', 'is_credit_transaction' => $credit, 'created_at' => now()->subDays($daysAgo), 'updated_at' => now()]);
}
DB::table('invoices')->where('user_id', $customer->id)->where('status', 'pending')->orderBy('id')->limit(1)->update(['due_at' => now()->subDays(2)->toDateString()]);
DB::table('users')->where('id', $customer->id)->update(['created_at' => now()->subDays(40)]);

$admin = User::where('email', 'grace@example.com')->firstOrFail();
$orders = DB::table('orders')->orderBy('id')->pluck('id');
DB::table('orders')->where('id', $orders[0])->update(['fraud_hold' => true]);
$serviceIds = DB::table('services')->where('user_id', $customer->id)->orderBy('id')->limit(2)->pluck('id');
$customerOrder = DB::table('orders')->insertGetId(['user_id' => $customer->id, 'currency_code' => 'GBP', 'created_at' => now()->subDays(1), 'updated_at' => now()]);
DB::table('services')->whereIn('id', $serviceIds)->update(['order_id' => $customerOrder]);
DB::table('fraud_checks')->insert([
    ['user_id' => $admin->id, 'order_id' => $orders[0], 'context' => 'checkout', 'status' => 'REVIEW', 'score' => 55, 'reference' => 'FLP-1', 'ip_address' => '198.51.100.7',
        'response' => json_encode(['remaining_credits' => '480', 'ip_geolocation' => ['country_name' => 'Germany'], 'fraudlabspro_rules' => ['High risk country', 7, 'Proxy detected']]),
        'decision' => null, 'decided_by' => null, 'decided_at' => null, 'created_at' => now()->subDays(3), 'updated_at' => now()],
    ['user_id' => $admin->id, 'order_id' => $orders[0], 'context' => 'checkout', 'status' => 'REJECT', 'score' => 92, 'reference' => 'FLP-2', 'ip_address' => '198.51.100.8',
        'response' => json_encode(['remaining_credits' => 479, 'fraudlabspro_rules' => 'Single rule']),
        'decision' => 'approved', 'decided_by' => $admin->id, 'decided_at' => now()->subDay(), 'created_at' => now()->subDays(2), 'updated_at' => now()],
    ['user_id' => $customer->id, 'order_id' => $customerOrder, 'context' => 'checkout', 'status' => 'APPROVE', 'score' => null, 'reference' => null, 'ip_address' => null,
        'response' => null, 'decision' => null, 'decided_by' => null, 'decided_at' => null, 'created_at' => now()->subDays(1), 'updated_at' => now()],
]);

DB::table('audits')->insert([
    ['user_type' => 'App\\Models\\User', 'user_id' => $admin->id, 'event' => 'updated', 'auditable_type' => 'App\\Models\\Service', 'auditable_id' => 1,
        'old_values' => json_encode(['status' => 'pending', 'price' => 2.5, 'password' => 'x', 'meta' => ['a' => 'b/c', 'é' => true]]), 'new_values' => json_encode(['status' => 'active', 'price' => 3, 'label' => str_repeat('L', 320)]),
        'url' => 'https://core.nodebyte.test/admin/' . str_repeat('p', 250), 'ip_address' => '203.0.113.5', 'user_agent' => 'x', 'tags' => null, 'created_at' => now()->subHour(), 'updated_at' => now()],
    ['user_type' => null, 'user_id' => null, 'event' => 'created', 'auditable_type' => 'App\\Models\\Invoice', 'auditable_id' => 2,
        'old_values' => '[]', 'new_values' => json_encode(['status' => 'pending', 'flag' => false, 'note' => null]), 'url' => null, 'ip_address' => null, 'user_agent' => null, 'tags' => null, 'created_at' => now(), 'updated_at' => now()],
]);
DB::table('email_logs')->insert([
    ['user_id' => $customer->id, 'subject' => 'Welcome', 'to' => 'ada@example.com', 'body' => '<p>Hello</p>', 'sent_at' => now()->subMinutes(5), 'status' => 'sent', 'error' => null, 'job_uuid' => null, 'created_at' => now()->subMinutes(6), 'updated_at' => now()],
    ['user_id' => null, 'subject' => 'Invoice', 'to' => 'grace@example.com', 'body' => 'b', 'sent_at' => null, 'status' => 'failed', 'error' => str_repeat('E', 600), 'job_uuid' => null, 'created_at' => now(), 'updated_at' => now()],
]);
DB::table('debug_logs')->insert([
    ['type' => 'exception', 'context' => json_encode(['message' => 'Boom happened', 'file' => '/var/www/app/Http/Thing.php', 'line' => 42]), 'created_at' => now(), 'updated_at' => now()],
    ['type' => 'http', 'context' => json_encode(['method' => 'GET', 'url' => 'https://api.example/x', 'response_status' => 502]), 'created_at' => now(), 'updated_at' => now()],
]);
DB::table('failed_jobs')->insert([
    ['uuid' => 'a1b2c3', 'connection' => 'database', 'queue' => 'default', 'payload' => json_encode(['displayName' => 'App\\Jobs\\Server\\CreateJob']), 'exception' => "RuntimeException: nope\n#0 trace line", 'failed_at' => now()],
]);

foreach ([[0, 'invoices_created', 3], [0, 'invoices_created', 2], [1, 'services_suspended', 1], [5, 'tickets_closed', 4], [40, 'invoice_charged', 9], [2, 'unknown_key', 7]] as [$daysAgo, $key, $value]) {
    DB::table('cron_stats')->insert(['key' => $key, 'value' => $value, 'date' => now()->subDays($daysAgo)->toDateString(), 'created_at' => now(), 'updated_at' => now()]);
}
DB::table('settings')->insert([
    ['key' => 'last_scheduler_run', 'value' => now()->subMinutes(2)->toDateTimeString(), 'type' => 'string', 'encrypted' => false, 'settingable_type' => 'App\\Models\\CronStat', 'settingable_id' => null, 'created_at' => now(), 'updated_at' => now()],
    ['key' => 'last_cron_run', 'value' => now()->subHours(30)->toDateTimeString(), 'type' => 'string', 'encrypted' => false, 'settingable_type' => 'App\\Models\\CronStat', 'settingable_id' => null, 'created_at' => now(), 'updated_at' => now()],
]);

DB::table('user_sessions')->where('user_agent', 'like', '%Firefox%')->update(['ulid' => '01jaaaaaaaaaaaaaaaaaaaaaa1']);
DB::table('user_sessions')->where('token_hash', hash('sha256', 'parity-customer-token'))->update(['ulid' => '01jbbbbbbbbbbbbbbbbbbbbbb2']);

echo 'seeded admin';
