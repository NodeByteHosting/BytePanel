<?php

use App\Models\Product;
use App\Models\Setting;
use App\Models\User;
use Illuminate\Support\Facades\DB;

Setting::updateOrCreate(['key' => 'tax_type', 'settingable_type' => null, 'settingable_id' => null], ['value' => 'exclusive', 'type' => 'string']);
Setting::updateOrCreate(['key' => 'tos', 'settingable_type' => null, 'settingable_id' => null], ['value' => 'https://nodebyte.test/terms', 'type' => 'string']);

$customer = User::where('email', 'Ada.Lovelace@Example.com')->firstOrFail();
$admin = User::where('email', 'grace@example.com')->firstOrFail();
$lite = Product::where('name', 'GAME-LITE')->firstOrFail();
$plus = Product::where('name', 'GAME-PLUS')->firstOrFail();
$free = Product::where('name', 'FREE-TRIAL')->firstOrFail();
$tie = Product::where('name', 'TIE')->firstOrFail();

$option = fn (string $name, string $type, int $sort, ?int $parent = null) => DB::table('config_options')->insertGetId(['name' => $name, 'type' => $type, 'sort' => $sort, 'parent_id' => $parent, 'hidden' => false, 'created_at' => now(), 'updated_at' => now()]);
$backups = $option('Backups', 'checkbox', 5);
$backupChild = $option('Daily backups', 'checkbox', 0, $backups);
$plan = DB::table('plans')->insertGetId(['name' => 'b', 'priceable_type' => 'App\\Models\\ConfigOption', 'priceable_id' => $backupChild, 'type' => 'recurring', 'billing_period' => 1, 'billing_unit' => 'month', 'sort' => 0]);
DB::table('prices')->insert(['plan_id' => $plan, 'currency_code' => 'GBP', 'price' => 1.33, 'setup_fee' => 0.5]);
$hostname = $option('Hostname', 'text', 6);
foreach ([$backups, $hostname] as $id) {
    DB::table('config_option_products')->insert(['config_option_id' => $id, 'product_id' => $lite->id]);
}
$memory = DB::table('config_options')->where('name', 'Memory')->whereNull('parent_id')->value('id');
$disk = DB::table('config_options')->where('name', 'Disk')->whereNull('parent_id')->value('id');
$eight = DB::table('config_options')->where('name', '8 GB')->value('id');
$fifty = DB::table('config_options')->where('name', '50 GB')->value('id');
$sameA = DB::table('config_options')->where('name', 'Same Sort A')->value('id');
$sameB = DB::table('config_options')->where('name', 'Same Sort B')->value('id');

$coupon = fn (array $values) => DB::table('coupons')->insertGetId(array_merge(['type' => 'percentage', 'applies_to' => 'all', 'code' => 'C', 'value' => 10, 'created_at' => now(), 'updated_at' => now()], $values));
$tenOff = $coupon(['code' => 'TENOFF', 'value' => 10]);
$setupOnly = $coupon(['code' => 'FREESETUP', 'type' => 'fixed', 'applies_to' => 'setup_fee', 'value' => 50]);
$plusOnly = $coupon(['code' => 'PLUSONLY', 'type' => 'fixed', 'value' => 3.333]);
DB::table('coupon_products')->insert(['coupon_id' => $plusOnly, 'product_id' => $plus->id]);

$cart = function (string $ulid, ?int $user, ?int $couponId, string $currency, array $items) {
    $id = DB::table('carts')->insertGetId(['ulid' => $ulid, 'user_id' => $user, 'coupon_id' => $couponId, 'currency_code' => $currency, 'created_at' => now(), 'updated_at' => now()]);
    foreach ($items as [$product, $quantity, $options, $checkout]) {
        DB::table('cart_items')->insert(['cart_id' => $id, 'product_id' => $product->id, 'plan_id' => $product->plans()->first()->id, 'quantity' => $quantity,
            'config_options' => $options === null ? null : json_encode($options), 'checkout_config' => $checkout === null ? null : json_encode($checkout), 'created_at' => now(), 'updated_at' => now()]);
    }
};
$liteOptions = fn (bool $backup) => [
    ['option_id' => $memory, 'option_name' => 'Memory', 'option_type' => 'select', 'value' => (string) $eight, 'value_name' => '8 GB'],
    ['option_id' => (string) $disk, 'option_name' => 'Disk', 'option_type' => 'select', 'value' => $fifty, 'value_name' => '50 GB'],
    ['option_id' => $sameA, 'option_name' => 'Same Sort A', 'option_type' => 'select', 'value' => null, 'value_name' => null],
    ['option_id' => $sameB, 'option_name' => 'Same Sort B', 'option_type' => 'select', 'value' => '', 'value_name' => ''],
    ['option_id' => $backups, 'option_name' => 'Backups', 'option_type' => 'checkbox', 'value' => $backup ? '1' : null, 'value_name' => $backup ? 'Yes' : null],
    ['option_id' => $hostname, 'option_name' => 'Hostname', 'option_type' => 'text', 'value' => 'mc.example', 'value_name' => 'mc.example'],
];

$cart('01jcarta0000000000000000a1', null, null, 'GBP', [[$lite, 2, $liteOptions(true), ['server_name' => 'Ada world']], [$free, 1, [], null]]);
$cart('01jcartb0000000000000000b2', $customer->id, $tenOff, 'GBP', [[$lite, 1, $liteOptions(false), []], [$plus, 3, null, ['a', 'b']]]);
$cart('01jcartc0000000000000000c3', $customer->id, $setupOnly, 'GBP', [[$plus, 1, [], null], [$tie, 1, [['option_id' => $memory, 'option_name' => 'Memory', 'option_type' => 'select', 'value' => $eight, 'value_name' => '8 GB']], null]]);
$cart('01jcartd0000000000000000d4', $admin->id, $plusOnly, 'EUR', [[$plus, 2, [], null], [$lite, 1, $liteOptions(true), null]]);
$cart('01jcarte0000000000000000e5', null, null, 'GBP', []);

echo 'seeded cart';
