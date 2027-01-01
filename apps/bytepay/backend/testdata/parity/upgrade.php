<?php

use App\Models\Product;
use App\Models\Service;
use App\Models\User;
use Illuminate\Support\Facades\DB;

$lite = Product::where('name', 'GAME-LITE')->firstOrFail();
$hidden = Product::where('name', 'HIDDEN-VPS')->firstOrFail();
$customer = User::where('email', 'Ada.Lovelace@Example.com')->firstOrFail();

$option = function (int $id, string $name, ?int $parent, array $prices = []) {
    DB::table('config_options')->insert(['id' => $id, 'name' => $name, 'type' => $parent ? null : 'select', 'parent_id' => $parent, 'hidden' => false, 'upgradable' => $parent === null, 'sort' => $id % 100, 'created_at' => now(), 'updated_at' => now()]);
    foreach ($prices as [$period, $unit, $amount]) {
        $plan = DB::table('plans')->insertGetId(['name' => "{$name} {$unit}", 'priceable_type' => 'App\\Models\\ConfigOption', 'priceable_id' => $id, 'type' => 'recurring', 'billing_period' => $period, 'billing_unit' => $unit, 'sort' => 0]);
        DB::table('prices')->insert(['plan_id' => $plan, 'currency_code' => 'GBP', 'price' => $amount, 'setup_fee' => 0]);
    }
};
$option(900, 'CPU', null);
$option(901, '2 cores', 900, [[1, 'month', 2]]);
$option(902, '4 cores', 900, [[1, 'month', 5.5]]);
$option(903, '8 cores', 900, [[1, 'year', 80]]);
$option(910, 'Region', null);
$option(911, 'EU', 910, [[1, 'month', 0]]);
foreach ([[900, $lite->id], [910, $lite->id], [900, $hidden->id]] as [$optionId, $productId]) {
    DB::table('config_option_products')->insert(['config_option_id' => $optionId, 'product_id' => $productId]);
}

$services = Service::where('user_id', $customer->id)->orderBy('id')->get();
$first = $services[0];
DB::table('service_configs')->insert(['configurable_type' => Service::class, 'configurable_id' => $first->id, 'config_option_id' => 900, 'config_value_id' => 902, 'created_at' => now(), 'updated_at' => now()]);
$tenOff = DB::table('coupons')->where('code', 'TENOFF')->value('id');
DB::table('coupons')->where('id', $tenOff)->update(['recurring' => 0]);
DB::table('services')->where('id', $first->id)->update(['coupon_id' => $tenOff, 'expires_at' => now()->addDays(12)->toDateString()]);
DB::table('services')->where('id', $services[5]->id)->update(['expires_at' => null]);

echo 'seeded upgrade';
