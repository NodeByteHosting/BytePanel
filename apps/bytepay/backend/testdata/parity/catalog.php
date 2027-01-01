<?php

use App\Models\Category;
use App\Models\Currency;
use App\Models\Plan;
use App\Models\Price;
use App\Models\Product;

foreach ([['USD', '$', '1,000.00'], ['GBP', '£', '1,000.00'], ['EUR', '€', '1.000,00']] as [$code, $prefix, $format]) {
    Currency::firstOrCreate(['code' => $code], ['name' => $code, 'prefix' => $prefix, 'format' => $format]);
}

$hub = Category::create(['name' => 'Game Servers', 'slug' => 'game-servers', 'description' => '<p>Games</p>', 'sort' => 1]);
$child = Category::create(['name' => 'Minecraft', 'slug' => 'minecraft', 'parent_id' => $hub->id, 'sort' => 2]);
$vps = Category::create(['name' => 'VPS Servers', 'slug' => 'vps-servers', 'sort' => 3]);

$make = function (Category $category, string $name, ?string $slug, array $plans, bool $hidden = false, ?int $stock = null, ?int $sort = null) {
    $product = Product::create(['category_id' => $category->id, 'name' => $name, 'slug' => $slug, 'description' => "<p>{$name}</p>", 'hidden' => $hidden, 'stock' => $stock, 'sort' => $sort]);
    foreach ($plans as $i => [$type, $period, $unit, $prices]) {
        $plan = $product->plans()->create(['name' => "Plan {$i}", 'type' => $type, 'billing_period' => $period, 'billing_unit' => $unit, 'sort' => $i]);
        foreach ($prices as $code => [$price, $setup]) {
            $plan->prices()->create(['currency_code' => $code, 'price' => $price, 'setup_fee' => $setup]);
        }
    }
};

$make($child, 'GAME-LITE', 'game-lite', [['recurring', 1, 'month', ['GBP' => [2.5, null], 'USD' => [3.31, 0], 'EUR' => [2.99, 1.5]]], ['recurring', 1, 'year', ['GBP' => [25, null]]]], sort: 1);
$make($child, 'GAME-PLUS', null, [['recurring', 1, 'month', ['GBP' => [15, 5]]]], stock: 0, sort: 2);
$make($hub, 'FREE-TRIAL', 'free', [['free', null, null, []]]);
$make($vps, 'HIDDEN-VPS', 'hidden-vps', [['recurring', 1, 'month', ['GBP' => [9, null]]]], hidden: true);
$make($vps, 'E5-STARTER', 'e5-starter', [], stock: 3);

echo 'seeded ' . Product::count() . ' products';
