<?php

use App\Models\Currency;
use App\Models\Invoice;
use App\Models\InvoiceItem;
use App\Models\InvoiceTransaction;
use App\Models\Product;
use App\Models\Service;
use App\Models\Setting;
use App\Models\User;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

date_default_timezone_set('Europe/London');

Currency::updateOrCreate(['code' => 'EUR'], ['name' => 'Euro', 'prefix' => null, 'suffix' => ' €', 'format' => '1.000,00']);
Currency::firstOrCreate(['code' => 'SEK'], ['name' => 'Krona', 'prefix' => null, 'suffix' => ' kr', 'format' => '1 000,00']);
Setting::updateOrCreate(['key' => 'invoice_proforma', 'settingable_type' => null, 'settingable_id' => null], ['value' => '1', 'type' => 'boolean']);

$customer = User::where('email', 'Ada.Lovelace@Example.com')->firstOrFail();
$admin = User::where('email', 'grace@example.com')->firstOrFail();
$lite = Product::where('name', 'GAME-LITE')->firstOrFail();
$plus = Product::where('name', 'GAME-PLUS')->firstOrFail();
$free = Product::where('name', 'FREE-TRIAL')->firstOrFail();

$services = [
    [$lite, 'active', 'GBP', 3.31, 3, null, now()->addMonth(), false],
    [$plus, 'active', 'EUR', 15, 1, 'My survival world', now()->addDays(9), true],
    [$free, 'pending', 'USD', 0, 1, '', null, false],
    [$lite, 'suspended', 'SEK', 1234.567, 2, null, now()->subDays(2), false],
    [$plus, 'cancelled', 'GBP', 19.99, 7, null, now()->subMonth(), true],
    [$lite, 'active', 'XXX', 2.5, 1, null, now()->addYear(), false],
];
foreach ($services as $i => [$product, $status, $currency, $price, $quantity, $label, $expires, $cancel]) {
    $service = Service::withoutEvents(fn () => Service::forceCreate([
        'user_id' => $customer->id,
        'product_id' => $product->id,
        'plan_id' => $product->plans()->first()->id,
        'status' => $status,
        'currency_code' => $currency,
        'price' => $price,
        'quantity' => $quantity,
        'label' => $label,
        'expires_at' => $expires,
        'created_at' => now()->subMinutes(60 - $i),
        'updated_at' => now(),
    ]));
    if ($cancel) {
        DB::table('service_cancellations')->insert(['service_id' => $service->id, 'type' => 'end_of_period', 'reason' => 'Too slow', 'created_at' => now(), 'updated_at' => now()]);
    }
}

$invoice = function (User $user, string $status, string $currency, ?string $number, array $items, array $payments, $due) {
    return Invoice::withoutEvents(function () use ($user, $status, $currency, $number, $items, $payments, $due) {
        $model = Invoice::forceCreate(['user_id' => $user->id, 'status' => $status, 'currency_code' => $currency, 'number' => $number, 'due_at' => $due]);
        foreach ($items as [$description, $price, $quantity]) {
            InvoiceItem::withoutEvents(fn () => InvoiceItem::forceCreate(['invoice_id' => $model->id, 'description' => $description, 'price' => $price, 'quantity' => $quantity]));
        }
        foreach ($payments as [$amount, $state]) {
            InvoiceTransaction::withoutEvents(fn () => InvoiceTransaction::forceCreate(['invoice_id' => $model->id, 'amount' => $amount, 'status' => $state]));
        }

        return $model;
    });
};

$invoice($customer, 'pending', 'GBP', null, [['Game server', 3.31, 3], ['Setup', 1.005, 1]], [], now()->addDays(7));
$invoice($customer, 'pending', 'EUR', 'NB-1001', [['VPS', 1234.5, 2]], [['500.00', 'succeeded'], ['100.00', 'processing']], now()->addDays(3));
$invoice($customer, 'paid', 'SEK', 'NB-1002', [['Storage', 19.99, 7]], [['139.93', 'succeeded']], now()->subDays(10));
$invoice($customer, 'cancelled', 'USD', 'NB-1003', [], [], null);
$invoice($customer, 'pending', 'GBP', '', [['Empty number', 0.1 + 0.2, 1]], [['0.10', 'failed']], now());
for ($i = 1; $i <= 41; $i++) {
    $invoice($admin, $i % 4 === 0 ? 'paid' : 'pending', 'GBP', 'NB-A' . $i, [["Line {$i}", $i * 1.15, 1]], [], now()->addDays($i));
}

Setting::updateOrCreate(['key' => 'tax_enabled', 'settingable_type' => null, 'settingable_id' => null], ['value' => '1', 'type' => 'boolean']);
Setting::updateOrCreate(['key' => 'company_name', 'settingable_type' => null, 'settingable_id' => null], ['value' => 'NodeByte Test', 'type' => 'string']);
DB::table('tax_rates')->insert([
    ['name' => 'VAT', 'rate' => 20, 'country' => 'GB', 'created_at' => now(), 'updated_at' => now()],
    ['name' => 'Tax', 'rate' => 7.5, 'country' => 'all', 'created_at' => now(), 'updated_at' => now()],
]);

$property = fn (string $key, bool $show) => DB::table('custom_properties')->insertGetId([
    'name' => ucfirst($key), 'key' => $key, 'type' => 'string', 'model' => User::class,
    'non_editable' => false, 'required' => false, 'show_on_invoice' => $show,
]);
DB::table('properties')->where('model_id', $customer->id)->where('key', 'address')->update(['custom_property_id' => $property('address', true)]);
$customer->properties()->create(['key' => 'company', 'name' => 'Company', 'value' => "  \t", 'custom_property_id' => $property('company', true)]);
$customer->properties()->create(['key' => 'vat', 'name' => 'VAT', 'value' => 'GB123', 'custom_property_id' => $property('vat', false)]);
$customer->properties()->create(['key' => 'city', 'name' => 'City', 'value' => 'London', 'custom_property_id' => $property('city', true)]);

$stripe = DB::table('extensions')->insertGetId(['name' => 'Stripe', 'extension' => 'Stripe', 'type' => 'gateway', 'enabled' => true, 'created_at' => now(), 'updated_at' => now()]);
$gone = DB::table('extensions')->insertGetId(['name' => 'Old Gateway', 'extension' => 'PayPal', 'type' => 'gateway', 'enabled' => true, 'created_at' => now(), 'updated_at' => now(), 'deleted_at' => now()]);

$first = Invoice::where('user_id', $customer->id)->orderBy('id')->first();
$eur = Invoice::where('number', 'NB-1001')->first();
$sek = Invoice::where('number', 'NB-1002')->first();
$service = Service::where('user_id', $customer->id)->orderBy('id')->first();
$upgrade = DB::table('service_upgrades')->insertGetId(['service_id' => $service->id + 1, 'plan_id' => $service->plan_id, 'product_id' => $service->product_id, 'invoice_id' => $first->id, 'status' => 'pending', 'type' => 'product', 'created_at' => now(), 'updated_at' => now()]);
$items = [
    [$first->id, 'Renewal', 2.49, 2, Service::class, $service->id],
    [$first->id, 'Upgrade', 4.2, 1, 'App\Models\ServiceUpgrade', $upgrade],
    [$first->id, null, 0.75, 1, Service::class, 9999],
    [$first->id, 'Missing upgrade', 1, 1, 'App\Models\ServiceUpgrade', 9999],
];
foreach ($items as [$invoiceId, $description, $price, $quantity, $type, $ref]) {
    DB::table('invoice_items')->insert(['invoice_id' => $invoiceId, 'description' => $description, 'price' => $price, 'quantity' => $quantity, 'reference_type' => $type, 'reference_id' => $ref, 'created_at' => now(), 'updated_at' => now()]);
}

$stamp = now()->subDays(2)->startOfSecond();
$transactions = [
    [$first->id, $stripe, 'pi_123', 5, 'succeeded', false, $stamp],
    [$first->id, $stripe, null, 2, 'succeeded', true, $stamp],
    [$first->id, $gone, 'old_1', 1.5, 'failed', false, now()->subDays(5)],
    [$first->id, null, 'manual', 0.5, 'processing', false, now()->subDay()],
    [$first->id, $stripe, 'pi_124', 3, 'refunded', false, $stamp],
];
foreach ($transactions as [$invoiceId, $gateway, $reference, $amount, $state, $credit, $at]) {
    DB::table('invoice_transactions')->insert(['invoice_id' => $invoiceId, 'gateway_id' => $gateway, 'transaction_id' => $reference, 'amount' => $amount, 'status' => $state, 'is_credit_transaction' => $credit, 'created_at' => $at, 'updated_at' => $at]);
}

DB::table('invoice_snapshots')->insert([
    ['invoice_id' => $eur->id, 'name' => 'Ada Snapshot', 'properties' => json_encode(['line1' => 'Snap Street 1', 'blank' => '   ', 'none' => null, 'zip' => '1234 AB', 'list' => [], 'n' => 0, 'url' => 'https://a.example/x']), 'tax_name' => 'BTW', 'tax_rate' => 21, 'tax_country' => 'NL', 'bill_to' => "Snapshot Co\nAmsterdam", 'created_at' => now(), 'updated_at' => now()],
    ['invoice_id' => $sek->id, 'name' => null, 'properties' => '[]', 'tax_name' => '', 'tax_rate' => null, 'tax_country' => null, 'bill_to' => '0', 'created_at' => now(), 'updated_at' => now()],
]);

$server = fn (string $extension, bool $deleted = false) => DB::table('extensions')->insertGetId(['name' => $extension, 'extension' => $extension, 'type' => 'server', 'enabled' => true, 'created_at' => now(), 'updated_at' => now(), 'deleted_at' => $deleted ? now() : null]);
$hidden = Product::where('name', 'HIDDEN-VPS')->firstOrFail();
$starter = Product::where('name', 'E5-STARTER')->firstOrFail();
$lite->forceFill(['server_id' => $server('Pterodactyl')])->save();
$plus->forceFill(['server_id' => $server('CPanel')])->save();
$free->forceFill(['server_id' => $server('ObjectStorage')])->save();
$hidden->forceFill(['server_id' => $server('Convoy', true)])->save();
$starter->forceFill(['server_id' => $server('Plesk')])->save();

foreach ([[$lite, $plus], [$lite, $hidden], [$lite, $starter], [$plus, $hidden]] as [$from, $to]) {
    DB::table('product_upgrades')->insert(['product_id' => $from->id, 'upgrade_id' => $to->id, 'created_at' => now(), 'updated_at' => now()]);
}

$option = fn (string $name, bool $hidden = false, bool $upgradable = false, ?int $parent = null) => DB::table('config_options')->insertGetId(['name' => $name, 'type' => $parent ? null : 'select', 'hidden' => $hidden, 'upgradable' => $upgradable, 'parent_id' => $parent, 'created_at' => now(), 'updated_at' => now()]);
$ram = $option('RAM');
$ram4 = $option('4 GB', parent: $ram);
$secret = $option('Secret', hidden: true);
$secretValue = $option('Hidden value', parent: $secret);
$location = $option('Location', upgradable: true);
DB::table('config_option_products')->insert(['config_option_id' => $location, 'product_id' => $free->id]);
DB::table('config_option_products')->insert(['config_option_id' => $secret, 'product_id' => $plus->id]);

$customerServices = Service::where('user_id', $customer->id)->orderBy('id')->get();
$vpsService = Service::withoutEvents(fn () => Service::forceCreate(['user_id' => $customer->id, 'product_id' => $hidden->id, 'plan_id' => $hidden->plans()->first()->id, 'status' => 'active', 'currency_code' => 'GBP', 'price' => 9, 'quantity' => 1, 'expires_at' => now()->addMonth()]));
$adminService = Service::withoutEvents(fn () => Service::forceCreate(['user_id' => $admin->id, 'product_id' => $lite->id, 'plan_id' => $lite->plans()->first()->id, 'status' => 'active', 'currency_code' => 'GBP', 'price' => 2.5, 'quantity' => 1]));
$configs = [
    [$customerServices[0]->id, $ram, $ram4],
    [$customerServices[0]->id, $secret, $secretValue],
    [$customerServices[0]->id, $location, $option('Amsterdam', parent: $location)],
    [$customerServices[3]->id, $ram, $ram4],
];
foreach ($configs as [$serviceId, $optionId, $valueId]) {
    DB::table('service_configs')->insert(['configurable_type' => Service::class, 'configurable_id' => $serviceId, 'config_option_id' => $optionId, 'config_value_id' => $valueId, 'created_at' => now(), 'updated_at' => now()]);
}

$agreement = fn (string $name, bool $deleted) => DB::table('billing_agreements')->insertGetId(['ulid' => (string) Str::ulid(), 'user_id' => $customer->id, 'gateway_id' => $stripe, 'name' => $name, 'type' => 'card', 'external_reference' => 'ref_' . $name, 'created_at' => now(), 'updated_at' => now(), 'deleted_at' => $deleted ? now() : null]);
$customerServices[0]->forceFill(['billing_agreement_id' => $agreement('Visa 4242', false)])->saveQuietly();
$customerServices[5]->forceFill(['billing_agreement_id' => $agreement('Old card', true)])->saveQuietly();

$pendingLater = $invoice($customer, 'pending', 'GBP', 'NB-2001', [], [], now());
DB::table('invoice_items')->insert(['invoice_id' => $pendingLater->id, 'description' => 'Later renewal', 'price' => 2.5, 'quantity' => 1, 'reference_type' => Service::class, 'reference_id' => $customerServices[0]->id, 'created_at' => now(), 'updated_at' => now()]);
DB::table('invoice_items')->insert(['invoice_id' => $sek->id, 'description' => 'Paid renewal', 'price' => 1, 'quantity' => 1, 'reference_type' => Service::class, 'reference_id' => $customerServices[3]->id, 'created_at' => now(), 'updated_at' => now()]);
DB::table('invoice_items')->insert(['invoice_id' => $pendingLater->id, 'description' => 'VPS renewal', 'price' => 9, 'quantity' => 1, 'reference_type' => Service::class, 'reference_id' => $vpsService->id, 'created_at' => now(), 'updated_at' => now()]);

echo 'seeded billing';
