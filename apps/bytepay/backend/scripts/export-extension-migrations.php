<?php

require getcwd() . '/vendor/autoload.php';
$app = require getcwd() . '/bootstrap/app.php';
$app->make(Illuminate\Contracts\Console\Kernel::class)->bootstrap();

use Illuminate\Support\Facades\DB;

$capture = function (callable $run): array {
    DB::flushQueryLog();
    DB::enableQueryLog();
    $failed = null;
    try {
        $run();
    } catch (Illuminate\Database\QueryException $e) {
        $failed = $e->getSql();
    }
    $queries = DB::getQueryLog();
    DB::disableQueryLog();
    if ($failed !== null) {
        $queries[] = ['query' => $failed, 'bindings' => []];
    }
    $out = [];
    foreach ($queries as $query) {
        $sql = trim($query['query']);
        if (preg_match('/^(select|show)\b/i', $sql)) {
            continue;
        }
        if (!empty($query['bindings'])) {
            throw new RuntimeException('Migration query has bindings: ' . $sql);
        }
        $out[] = $sql;
    }

    return $out;
};

$out = [];
foreach (['Affiliates', 'Announcements', 'Discord', 'FreeTrial', 'Knowledgebase'] as $name) {
    $files = glob(base_path("extensions/Others/$name/database/migrations/*.php"));
    usort($files, fn ($a, $b) => strcmp(basename($a), basename($b)));
    $migrations = [];
    foreach ($files as $file) {
        $migration = require $file;
        $migrations[] = ['name' => basename($file, '.php'), 'instance' => $migration];
    }
    $entries = [];
    foreach ($migrations as $m) {
        $entries[$m['name']] = ['name' => $m['name'], 'up' => $capture(fn () => $m['instance']->up()), 'down' => []];
    }
    foreach (array_reverse($migrations) as $m) {
        $entries[$m['name']]['down'] = method_exists($m['instance'], 'down') ? $capture(fn () => $m['instance']->down()) : null;
    }
    $out[$name] = array_values($entries);
}

file_put_contents(getenv('EXPORT_TO'), json_encode($out, JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE) . "\n");
