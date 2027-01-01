<?php

use Defuse\Crypto\Crypto;

$key = app('encrypter')->getKey();
$plain = [
    '{"client_id":"019a0000-0000-7000-8000-000000000000","redirect_uri":"https:\/\/panel.example\/cb","auth_code_id":"abc","scopes":["profile"],"user_id":"5","expire_time":1700000000,"code_challenge":null,"code_challenge_method":null}',
    '',
    str_repeat('x', 1000),
];

$out = ['key' => base64_encode($key), 'vectors' => []];
foreach ($plain as $p) {
    $out['vectors'][] = ['plain' => $p, 'cipher' => Crypto::encryptWithPassword($p, $key)];
}

file_put_contents(getenv('EXPORT_TO'), json_encode($out, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES) . "\n");
