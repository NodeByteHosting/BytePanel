<?php

use App\Models\Category;
use App\Models\Product;
use App\Models\Setting;
use Illuminate\Support\Facades\DB;

Setting::updateOrCreate(['key' => 'default_currency', 'settingable_type' => null, 'settingable_id' => null], ['value' => 'GBP', 'type' => 'string']);

$lite = Product::where('name', 'GAME-LITE')->firstOrFail();
$plus = Product::where('name', 'GAME-PLUS')->firstOrFail();
$starter = Product::where('name', 'E5-STARTER')->firstOrFail();

DB::table('products')->where('id', $lite->id)->update(['image' => 'products/lite.png', 'allow_quantity' => 'combined']);
DB::table('products')->where('id', $plus->id)->update(['description' => "Fast **game** server\n\n- 8 GB RAM\n- [ ] backups\n- [x] DDoS\n\n| a | b |\n|---|---|\n| 1 | 2 |"]);
DB::table('products')->where('id', $starter->id)->update(['description' => "   \n  ", 'image' => 'public/e5.png']);
DB::table('categories')->where('slug', 'vps-servers')->update(['description' => "## VPS\n\nVisit www.nodebyte.host or [click](javascript:alert(1))", 'image' => 'categories/vps.png']);
DB::table('categories')->where('slug', 'minecraft')->update(['description' => '']);

Category::create(['name' => 'Empty', 'slug' => 'empty', 'sort' => 4]);
$hiddenOnly = Category::create(['name' => 'Hidden Only', 'slug' => 'hidden-only', 'sort' => 5]);
$secret = Product::create(['category_id' => $hiddenOnly->id, 'name' => 'SECRET', 'slug' => 'secret', 'hidden' => true]);
$secret->plans()->create(['name' => 'm', 'type' => 'recurring', 'billing_period' => 1, 'billing_unit' => 'month'])->prices()->create(['currency_code' => 'GBP', 'price' => 1]);
$nested = Category::create(['name' => 'Nested Parent', 'slug' => 'nested', 'sort' => 4]);
Category::create(['name' => 'Nested Empty Child', 'slug' => 'nested-child', 'parent_id' => $nested->id, 'sort' => 1]);

$usdOnly = Product::create(['category_id' => $lite->category_id, 'name' => 'USD-ONLY', 'slug' => 'usd-only', 'sort' => 1]);
$usdOnly->plans()->create(['name' => 'usd', 'type' => 'recurring', 'billing_period' => 1, 'billing_unit' => 'month'])->prices()->create(['currency_code' => 'USD', 'price' => 4]);
$tie = Product::create(['category_id' => $lite->category_id, 'name' => 'TIE', 'slug' => 'tie', 'sort' => 1]);
foreach ([['Cheap A', 3], ['Cheap B', 3], ['Dear', 9]] as $i => [$name, $amount]) {
    $tie->plans()->create(['name' => $name, 'type' => 'recurring', 'billing_period' => $i + 1, 'billing_unit' => 'month', 'sort' => 1])
        ->prices()->create(['currency_code' => 'GBP', 'price' => $amount, 'setup_fee' => $i === 1 ? 2.5 : 0]);
}

$option = function (string $name, array $extra = []) {
    return DB::table('config_options')->insertGetId(array_merge(['name' => $name, 'type' => 'select', 'hidden' => false, 'created_at' => now(), 'updated_at' => now()], $extra));
};
$ram = $option('Memory', ['description' => 'Pick RAM', 'sort' => 2]);
$disk = $option('Disk', ['sort' => 1]);
$sameA = $option('Same Sort A', ['sort' => 3]);
$sameB = $option('Same Sort B', ['sort' => 3]);
$hiddenOption = $option('Hidden Option', ['hidden' => true]);
foreach ([$ram, $disk, $sameA, $sameB, $hiddenOption] as $id) {
    DB::table('config_option_products')->insert(['config_option_id' => $id, 'product_id' => $lite->id]);
}
DB::table('config_option_products')->insert(['config_option_id' => $ram, 'product_id' => $tie->id]);

$child = function (int $parent, string $name, int $sort, array $plans) use ($option) {
    $id = $option($name, ['parent_id' => $parent, 'type' => null, 'sort' => $sort]);
    foreach ($plans as $i => [$type, $period, $unit, $prices]) {
        $planId = DB::table('plans')->insertGetId(['name' => "{$name} {$i}", 'priceable_type' => 'App\\Models\\ConfigOption', 'priceable_id' => $id, 'type' => $type, 'billing_period' => $period, 'billing_unit' => $unit, 'sort' => $i]);
        foreach ($prices as $code => [$amount, $setup]) {
            DB::table('prices')->insert(['plan_id' => $planId, 'currency_code' => $code, 'price' => $amount, 'setup_fee' => $setup]);
        }
    }

    return $id;
};
$child($ram, '8 GB', 2, [['recurring', 1, 'month', ['GBP' => [4, 1.25], 'USD' => [5, 0]]], ['recurring', 1, 'year', ['GBP' => [40, null]]]]);
$child($ram, '4 GB', 1, [['recurring', 1, 'month', ['GBP' => [2, null]]]]);
$child($ram, 'Included', 0, [['free', null, null, []]]);
$child($ram, 'No plans', 3, []);
$child($ram, 'USD only', 4, [['recurring', 1, 'month', ['USD' => [1, 0]]]]);
$child($disk, '50 GB', 1, [['recurring', 3, 'month', ['GBP' => [6, 0]]], ['one-time', null, null, ['GBP' => [10, 1]]]]);
$child($disk, 'Zero price', 2, [['recurring', 1, 'month', ['GBP' => [0, 0]]]]);

echo 'seeded store';
