<?php

use Illuminate\Support\Facades\Artisan;
use Illuminate\Support\Facades\DB;

foreach (['Knowledgebase', 'Announcements'] as $extension) {
    Artisan::call('migrate', ['--path' => "extensions/Others/{$extension}/database/migrations", '--force' => true]);
}
DB::table('extensions')->where('extension', 'Announcements')->update(['enabled' => true]);

$category = fn (string $name, ?int $parent = null, bool $active = true, int $sort = 0, ?string $description = null) => DB::table('ext_kb_categories')->insertGetId([
    'name' => $name, 'slug' => Str::slug($name), 'parent_id' => $parent, 'is_active' => $active, 'sort_order' => $sort, 'description' => $description, 'created_at' => now(), 'updated_at' => now(),
]);
$billing = $category('Billing', null, true, 1, 'Payments & invoices');
$games = $category('Game Servers', null, true, 0);
$minecraft = $category('Minecraft', $games, true, 0);
$hiddenChild = $category('Inactive Child', $games, false, 1);
$emptyTop = $category('Empty Top', null, true, 2);
$inactiveTop = $category('Inactive Top', null, false, 3);
$viaChild = $category('Only Via Child', null, true, 2);
$grandchildHost = $category('Child With Articles', $viaChild, true, 0);
$alpha = $category('Alpha Same Sort', null, true, 1);

$article = function (int $categoryId, string $title, array $extra = []) {
    return DB::table('ext_kb_articles')->insertGetId(array_merge([
        'category_id' => $categoryId, 'title' => $title, 'slug' => Str::slug($title), 'summary' => null,
        'content' => "## {$title}\n\nSome **markdown** content with a [link](https://example.com) &amp; entities.",
        'is_active' => true, 'sort_order' => 0, 'published_at' => now()->subDay(), 'view_count' => 0,
        'created_at' => now()->subDays(3), 'updated_at' => now()->subDays(2),
    ], $extra));
};
$article($billing, 'Paying invoices', ['view_count' => 50, 'summary' => 'How to pay']);
$article($billing, 'Refund policy', ['view_count' => 50, 'content' => '<p>Refunds within <b>14 days</b>. ' . str_repeat('More details here. ', 20) . '</p>']);
$article($billing, 'Future article', ['published_at' => now()->addDay(), 'view_count' => 999]);
$article($billing, 'Inactive article', ['is_active' => false, 'view_count' => 999]);
$article($billing, 'No date article', ['published_at' => null, 'view_count' => 3, 'summary' => '0']);
$article($minecraft, 'Install mods', ['view_count' => 120, 'sort_order' => 2]);
$article($minecraft, 'Change version', ['view_count' => 7, 'sort_order' => 1, 'content' => "Line one\n\n- step one\n- step two\n\n漢字テキスト " . str_repeat('長', 90)]);
$article($hiddenChild, 'Hidden category article', ['view_count' => 500]);
$article($inactiveTop, 'Inactive top article', ['view_count' => 400]);
$article($grandchildHost, 'Grandchild article', ['view_count' => 1, 'summary' => 'Deep']);
$article($alpha, 'Alpha article', ['view_count' => 2]);
$article($games, 'Game server basics', ['view_count' => 7]);

foreach (range(1, 13) as $i) {
    DB::table('ext_announcements')->insert([
        'title' => "Announcement {$i}", 'slug' => "announcement-{$i}",
        'description' => $i % 3 === 0 ? '' : "Short description {$i}",
        'content' => "# News {$i}\n\nWe changed **things** &mdash; see <a href=\"/x\">here</a>. " . str_repeat('Detail ', 40),
        'is_active' => $i !== 5, 'published_at' => $i === 7 ? now()->addDay() : ($i === 9 ? null : now()->subHours($i)),
        'created_at' => now(), 'updated_at' => now(),
    ]);
}

Artisan::call('migrate', ['--path' => 'extensions/Others/FreeTrial/database/migrations', '--force' => true]);
$trialExtension = DB::table('extensions')->insertGetId(['name' => 'FreeTrial', 'extension' => 'FreeTrial', 'type' => 'other', 'enabled' => true, 'created_at' => now(), 'updated_at' => now()]);
foreach (['require_email_verification' => ['1', 'boolean'], 'enable_ip_limit' => ['1', 'boolean'], 'max_trials_per_ip' => ['2', 'integer']] as $key => [$value, $type]) {
    App\Models\Setting::create(['key' => $key, 'value' => $value, 'type' => $type, 'settingable_type' => 'App\\Models\\Extension', 'settingable_id' => $trialExtension]);
}
$customer = App\Models\User::where('email', 'Ada.Lovelace@Example.com')->firstOrFail();
$admin = App\Models\User::where('email', 'grace@example.com')->firstOrFail();
$free = App\Models\Product::where('name', 'FREE-TRIAL')->firstOrFail();
$lite = App\Models\Product::where('name', 'GAME-LITE')->firstOrFail();
$trial = fn (array $values) => DB::table('ext_free_trials')->insertGetId(array_merge([
    'name' => 'Trial', 'slug' => null, 'description' => null, 'product_id' => $free->id, 'plan_id' => $free->plans()->first()->id,
    'duration' => 3, 'duration_unit' => 'day', 'limit_per_user' => 1, 'stock' => null, 'enabled' => true, 'activation_method' => 'immediate',
    'show_to_guests' => true, 'sort' => 1, 'created_at' => now(), 'updated_at' => now(),
], $values));
$open = $trial(['name' => 'Open Trial', 'slug' => 'open-trial', 'description' => 'Try it', 'sort' => 1]);
$members = $trial(['name' => 'Members Trial', 'slug' => 'members', 'show_to_guests' => false, 'activation_method' => 'manual', 'duration_unit' => 'hour', 'sort' => 1]);
$stocked = $trial(['name' => 'Limited Trial', 'slug' => 'limited', 'stock' => 1, 'product_id' => $lite->id, 'plan_id' => $lite->plans()->first()->id, 'limit_per_user' => 5, 'sort' => 2]);
$trial(['name' => 'Disabled Trial', 'slug' => 'disabled', 'enabled' => false]);
$trial(['name' => 'Zero Limit', 'slug' => 'zero', 'limit_per_user' => 0, 'sort' => 3]);
$usedService = DB::table('services')->where('user_id', $customer->id)->where('status', 'active')->value('id');
DB::table('ext_free_trial_usages')->insert([
    ['free_trial_id' => $open, 'user_id' => $admin->id, 'ip_address' => '127.0.0.1', 'service_id' => null, 'activated_at' => now(), 'expires_at' => now()->addDay(), 'created_at' => now(), 'updated_at' => now()],
    ['free_trial_id' => $stocked, 'user_id' => $customer->id, 'ip_address' => '10.0.0.1', 'service_id' => $usedService, 'activated_at' => now(), 'expires_at' => now()->addDay(), 'created_at' => now(), 'updated_at' => now()],
]);

$tickets = DB::table('tickets')->where('user_id', $customer->id)->orderBy('id')->pluck('id');
DB::table('tickets')->where('id', $tickets[0])->update(['service_id' => $usedService, 'department' => 'Billing', 'updated_at' => now()->subHour()]);
DB::table('tickets')->where('id', $tickets[1])->update(['updated_at' => now()->subHours(3)]);
$message = fn (int $ticket, int $user, string $body, $at) => DB::table('ticket_messages')->insertGetId(['ticket_id' => $ticket, 'user_id' => $user, 'message' => $body, 'created_at' => $at, 'updated_at' => $at]);
$m1 = $message($tickets[0], $customer->id, "My server is **down**\nplease help <b>now</b>", now()->subHours(5));
$message($tickets[0], $admin->id, "Looking into it.\n\n- step one\n- step two", now()->subHours(4));
$message($tickets[0], $customer->id, 'Thanks! https://example.com/log', now()->subHours(2));
$message($tickets[2], $admin->id, 'Same time A', now()->subMinutes(30));
$message($tickets[2], $customer->id, 'Same time B', now()->subMinutes(30));
DB::table('ticket_message_attachments')->insert([
    ['uuid' => (string) Str::uuid(), 'filename' => 'screen.png', 'path' => 'tickets/a.png', 'filesize' => 2048, 'mime_type' => 'image/png', 'ticket_message_id' => $m1, 'created_at' => now(), 'updated_at' => now()],
    ['uuid' => (string) Str::uuid(), 'filename' => 'log.txt', 'path' => 'tickets/b.txt', 'filesize' => 12, 'mime_type' => 'text/plain', 'ticket_message_id' => $m1, 'created_at' => now(), 'updated_at' => now()],
]);
App\Models\Setting::updateOrCreate(['key' => 'ticket_departments', 'settingable_type' => null, 'settingable_id' => null], ['value' => json_encode(['Billing', 'Technical']), 'type' => 'array']);

echo 'seeded content';
