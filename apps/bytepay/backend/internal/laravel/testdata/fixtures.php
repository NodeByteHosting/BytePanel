<?php

use Illuminate\Support\Facades\Crypt;
use Illuminate\Support\Facades\Hash;
use Illuminate\Support\Facades\URL;

$strings = ['sk_test_123', '', 'unicode ✓ £ €', str_repeat('long-secret-', 20)];
$encrypted = [];
foreach ($strings as $plain) {
    $encrypted[] = ['plain' => $plain, 'payload' => Crypt::encryptString($plain)];
}

$passwords = [];
foreach (['correct horse', 'p@ssw0rd!', 'ünïcödé'] as $plain) {
    $passwords[] = ['plain' => $plain, 'hash' => Hash::make($plain)];
}

$signedRelative = URL::temporarySignedRoute(
    'api.v1.client.auth.email.verify',
    now()->addYears(50),
    ['id' => 42, 'hash' => sha1('ada@example.com')],
    absolute: false,
);

echo json_encode([
    'app_key' => config('app.key'),
    'encrypted' => $encrypted,
    'passwords' => $passwords,
    'signed_relative' => $signedRelative,
    'session_token' => ['token' => 'abc123', 'hash' => hash('sha256', 'abc123')],
], JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE);
