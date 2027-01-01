<?php

use App\Http\Resources\Client\Money;
use App\Models\Currency;

$values = [
    0, 1, 10, 0.5, 1.005, 2.675, 0.125, 1.115, 1.0049999, 0.285, 1.255, 8.325,
    0.1 + 0.2, 3.31 * 3, 19.99 * 7, 2.5 * 3, 4.35 * 100, 1.15 * 3, 0.07 * 3,
    1234567.891, 999999.995, 1000.005, 12.345, 12.355, -1.005, -0.004, -0.005,
    5.0E-5, 1.0E+15, 33.333333, 66.665, 2.385, 7.775, 10.0 / 3, 1.0 / 3 * 3,
];

$formats = ['1,000.00', '1.000,00', '1 000,00', '1 000.00', 'unknown'];
$cases = [];
foreach ($values as $value) {
    foreach ($formats as $format) {
        $currency = new Currency(['code' => 'TST', 'prefix' => '£', 'suffix' => ' TST', 'format' => $format]);
        $cases[] = ['value' => $value, 'format' => $format, 'money' => Money::make($value, $currency)];
    }
    $cases[] = ['value' => $value, 'format' => null, 'money' => Money::make($value, null)];
}

file_put_contents(getenv('EXPORT_TO'), json_encode($cases, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_PRESERVE_ZERO_FRACTION) . "\n");
